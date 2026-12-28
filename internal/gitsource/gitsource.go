// Package gitsource reads files from one commit of a Git repository. It runs the installed git and
// never checks anything out, so settings for files on disk change nothing. It trusts the objects of the
// repository; whoever does not has to compare what is read with digests.
//
// What it is given may come from someone else's pull request, and so may the configuration of a
// repository. Nothing in either can make git run a command or use another protocol.
package gitsource

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// schemes are the protocols that a URL can have. Only tests change them.
var schemes = []string{"https", "ssh"}

var isCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`).MatchString

// CheckURL reports why s cannot be the URL of a source. The error never repeats s, which may
// contain a password.
func CheckURL(s string) error {
	scheme, _, ok := strings.Cut(s, "://")
	u, err := url.Parse(s)
	allowed := false
	for _, a := range schemes {
		allowed = allowed || a == scheme
	}
	switch {
	case !ok || !allowed:
		return fmt.Errorf("has to start with %s://", strings.Join(schemes, ":// or "))
	case err != nil:
		return errors.New("is not a valid URL")
	case scheme == "ssh" && u.User != nil && strings.HasPrefix(u.User.Username(), "-"), strings.HasPrefix(u.Host, "-"):
		return errors.New("has a host or a user that starts with -")
	case scheme != "ssh" && u.User != nil:
		return errors.New("contains a user name, a password or a token; git gets them from its credential helper")
	case u.User != nil && strings.Contains(u.User.String(), ":"):
		return errors.New("contains a password")
	case u.RawQuery != "" || u.ForceQuery || strings.Contains(s, "#"):
		return errors.New("cannot have a part that starts with ? or #")
	}
	return nil
}

// CheckRef reports why ref cannot be the name of a branch or a tag.
func CheckRef(ref string) error {
	if strings.HasPrefix(ref, "-") {
		return errors.New("starts with -")
	}
	tag, branch := fullNames(ref)
	for _, full := range []string{tag, branch} {
		if _, err := (command{}).run("check-ref-format", full); errors.Is(err, errNoGit) {
			return err
		} else if err != nil {
			return errors.New("is not a name that a branch or a tag can have")
		}
	}
	return nil
}

// fullNames returns what ref can stand for. A tag comes before a branch.
func fullNames(ref string) (tag, branch string) { return "refs/tags/" + ref, "refs/heads/" + ref }

// CheckCommit reports why id is not a complete object id.
func CheckCommit(id string) error {
	if !isCommit(id) {
		return errors.New("has to be a complete commit id of 40 or 64 digits, in lower case")
	}
	return nil
}

// CheckPath reports why name cannot be the path of a file or directory in a source. The directory
// at the top is ".".
func CheckPath(name string) error {
	switch {
	case strings.HasPrefix(name, "-"):
		return errors.New("starts with -")
	case !fs.ValidPath(name) || strings.Contains(name, `\`):
		return errors.New("has to be a path inside the source repository, written with /, without . and ..")
	}
	return nil
}

// Repo is a repository on this machine.
type Repo struct {
	command command
	url     string // where to fetch from; empty for a checkout
	dir     string // of a cache
	offline bool   // a cache for which Tree fetches nothing
}

// Checkout returns the repository of a clone. Nothing is ever fetched for it.
func Checkout(dir string) (*Repo, error) {
	r := &Repo{command: command{global: []string{"-C", dir}}}
	if _, err := r.command.run("rev-parse", "--git-dir"); err != nil {
		return nil, fmt.Errorf("%s is not a Git repository that can be read: %w", filepath.ToSlash(dir), err)
	}
	return r, nil
}

// Cached returns the copy of the repository at url that is kept in the directory cache. It is
// created if there is none; nothing is fetched yet. Several runs can use a cache at the same time.
func Cached(cache, url string) (*Repo, error) {
	if err := CheckURL(url); err != nil {
		return nil, fmt.Errorf("the URL %w", err)
	}
	cache, err := filepath.Abs(cache)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(cache, fmt.Sprintf("%.16x", sha256.Sum256([]byte(url))))
	r := &Repo{command: command{global: []string{"--git-dir=" + dir}}, url: url, dir: dir}
	if r.exists() {
		return r, nil
	}
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return nil, err
	}
	// Another run never sees an incomplete repository, because it gets its name last.
	made, err := os.MkdirTemp(cache, "new-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(made)
	in := command{global: []string{"--git-dir=" + made}}
	if _, err := in.run("init", "--quiet", "--bare", "--template=", "--object-format=sha1"); err != nil {
		return nil, err
	}
	if err := os.Rename(made, dir); err != nil && !r.exists() { // another run may have been faster
		return nil, fmt.Errorf("cannot create the cache: %w; if %s exists, delete it", err, filepath.ToSlash(dir))
	}
	return r, nil
}

// Offline returns the same cache, but its Tree fetches nothing.
func (r *Repo) Offline() *Repo {
	o := *r
	o.offline = true
	return &o
}

func (r *Repo) exists() bool {
	_, err := r.command.run("rev-parse", "--git-dir")
	return err == nil
}

// Latest fetches the newest commit of a tag or branch and returns its id.
func (r *Repo) Latest(ref string) (string, error) {
	if err := CheckRef(ref); err != nil {
		return "", fmt.Errorf("the ref %q %w", ref, err)
	}
	tag, branch := fullNames(ref)
	peeled := tag + "^{}" // the commit of an annotated tag
	out, err := r.command.online("ls-remote", "--", r.url, peeled, tag, branch)
	if err != nil {
		return "", err
	}
	ids := map[string]string{}
	for line := range strings.Lines(string(out)) {
		id, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		ids[name] = id // ls-remote also returns names that only end like the ones asked for
	}
	for _, name := range []string{peeled, tag, branch} {
		if id, ok := ids[name]; ok {
			return id, r.need(id)
		}
	}
	return "", fmt.Errorf("the source repository has no tag and no branch %q", ref)
}

// Contains reports whether the history of a tag or branch has a commit that the repository has. For a
// cache, the server says where the tag or branch is now.
func (r *Repo) Contains(ref, commit string) (bool, error) {
	if err := CheckCommit(commit); err != nil {
		return false, fmt.Errorf("the commit %w", err)
	}
	find := r.Latest
	if r.url == "" {
		find = r.local
	}
	tip, err := find(ref)
	if err != nil {
		return false, err
	}
	_, err = r.command.run("merge-base", "--is-ancestor", commit, tip)
	var no *failed
	if !errors.As(err, &no) || no.code != 1 {
		return err == nil, err
	}
	// Where the history ends early, git gives the same answer.
	shallow, err := r.command.run("rev-parse", "--is-shallow-repository")
	if err == nil && strings.TrimSpace(string(shallow)) != "false" {
		err = fmt.Errorf("the history that the checkout has of %q does not say whether the commit %s is in it; %s", ref, commit, needsCompleteClone)
	}
	return false, err
}

// local returns the id of a tag or branch in a checkout. What the server had at the last fetch comes
// before a local branch, which can have commits that nobody else has.
func (r *Repo) local(ref string) (string, error) {
	if err := CheckRef(ref); err != nil {
		return "", fmt.Errorf("the ref %q %w", ref, err)
	}
	tag, branch := fullNames(ref)
	names := []string{tag, "refs/remotes/origin/" + ref, branch}
	out, says, err := r.command.start(nil, "", append([]string{"for-each-ref", "--format=%(objectname) %(refname)"}, names...))
	if err != nil {
		return "", err
	}
	if strings.Contains(says, "broken ref") {
		// git leaves such a ref out and goes on. Then a later name would count in its place.
		return "", fmt.Errorf("the checkout is damaged: git for-each-ref: %s", says)
	}
	ids := map[string]string{}
	for line := range strings.Lines(string(out)) {
		id, name, _ := strings.Cut(strings.TrimSpace(line), " ")
		ids[name] = id // for-each-ref also returns the names below the ones asked for
	}
	for _, name := range names {
		if id, ok := ids[name]; ok {
			return id, nil
		}
	}
	return "", fmt.Errorf("the checkout has no tag %q and no branch of this name, neither from origin nor its own; fetch it there", ref)
}

// Tree returns the files of a commit. A commit that is missing is fetched first, unless the
// repository is a checkout or offline.
func (r *Repo) Tree(commit string) (*Tree, error) {
	if err := CheckCommit(commit); err != nil {
		return nil, fmt.Errorf("the commit %w", err)
	}
	if err := r.need(commit); err != nil {
		return nil, err
	}
	return r.list(commit)
}

// need makes sure that the repository has the commit.
func (r *Repo) need(commit string) error {
	found, err := r.has(commit)
	if err != nil || found {
		return err
	}
	if r.url == "" {
		return fmt.Errorf("the checkout does not have the commit %s; %s", commit, needsCompleteClone)
	}
	if r.offline {
		return fmt.Errorf("the cache does not have the commit %s; run the command once without --offline", commit)
	}
	for _, refspecs := range [][]string{
		{commit + ":refs/bahamas/commits/" + commit}, // the ref keeps it from being removed as unused
		// Some servers only let one ask for what a branch or a tag points to.
		{"--prune", "+refs/heads/*:refs/bahamas/all/heads/*", "+refs/tags/*:refs/bahamas/all/tags/*"},
	} {
		fetchErr := r.fetch(refspecs...)
		// A run at the same time may have made this one fail and have fetched the commit itself.
		if found, err = r.has(commit); err != nil || found {
			return err
		}
		err = fetchErr
	}
	if err != nil {
		return err
	}
	if kind, err := r.kind(commit); err == nil && kind == "commit" {
		// git does not fetch again what a ref already points to.
		return fmt.Errorf("the cache is damaged: files of the commit %s are missing; delete the directory %s and try again", commit, filepath.ToSlash(r.dir))
	}
	return fmt.Errorf("the source repository does not have the commit %s", commit)
}

const needsCompleteClone = "it has to be a complete clone, neither shallow nor partial"

// has reports whether the repository has the commit, in a cache with all of its files. Another object
// with this id is an error.
func (r *Repo) has(commit string) (bool, error) {
	kind, err := r.kind(commit)
	switch {
	case err != nil:
		return false, err
	case kind == "commit" && r.url != "":
		// A fetch can store the objects one by one, the commit first. So a run at the same time, or one
		// that was stopped, may have left it without its files. rev-list fails if one is missing.
		_, err := r.command.run("rev-list", "--objects", "--no-walk", "--quiet", commit)
		return err == nil, nil
	case kind == "commit":
		return true, nil
	case strings.HasSuffix(kind, " missing"):
		return false, nil
	default:
		return false, fmt.Errorf("%s is a %s and not a commit", commit, kind)
	}
}

// kind returns the type of an object, or a text that ends with " missing".
func (r *Repo) kind(id string) (string, error) {
	out, err := r.command.runWith(id+"\n", "cat-file", "--batch-check=%(objecttype)")
	return strings.TrimSpace(string(out)), err
}

// fetch fetches refspecs. The first argument can be an option.
func (r *Repo) fetch(refspecs ...string) error {
	args := []string{"fetch", "--quiet", "--no-tags", "--no-recurse-submodules"}
	if strings.HasPrefix(refspecs[0], "--") {
		args, refspecs = append(args, refspecs[0]), refspecs[1:]
	}
	_, err := r.command.online(append(append(args, "--", r.url), refspecs...)...)
	return err
}
