// Package gitsource reads files from one commit of a Git repository. It runs the installed git and
// never checks anything out: every machine sees the bytes of the commit, whatever its settings are.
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
	for _, full := range fullNames(ref) {
		if _, err := (command{}).run("check-ref-format", full); errors.Is(err, errNoGit) {
			return err
		} else if err != nil {
			return errors.New("is not a name that a branch or a tag can have")
		}
	}
	return nil
}

// fullNames returns what ref can stand for. A tag comes before a branch.
func fullNames(ref string) []string { return []string{"refs/tags/" + ref, "refs/heads/" + ref} }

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
// created if there is none; nothing is fetched yet.
func Cached(cache, url string) (*Repo, error) {
	if err := CheckURL(url); err != nil {
		return nil, fmt.Errorf("the URL %w", err)
	}
	dir, err := filepath.Abs(filepath.Join(cache, fmt.Sprintf("%.16x", sha256.Sum256([]byte(url)))))
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	r := &Repo{command: command{global: []string{"--git-dir=" + dir}}, url: url}
	// It does no harm to a repository that exists, and it repairs one that is incomplete.
	if _, err := r.command.run("init", "--quiet", "--bare", "--template=", "--object-format=sha1"); err != nil {
		return nil, err
	}
	return r, nil
}

// Latest fetches the newest commit of a tag or branch and returns its id.
func (r *Repo) Latest(ref string) (string, error) {
	if err := CheckRef(ref); err != nil {
		return "", fmt.Errorf("the ref %q %w", ref, err)
	}
	names := fullNames(ref)
	out, err := r.command.online("ls-remote", "--", r.url, names[0], names[1])
	if err != nil {
		return "", err
	}
	there := map[string]bool{}
	for line := range strings.Lines(string(out)) {
		_, name, _ := strings.Cut(strings.TrimSpace(line), "\t")
		there[name] = true // ls-remote also returns names that only end like the ones asked for
	}
	for _, name := range names {
		if !there[name] {
			continue
		}
		if err := r.fetch("+" + name + ":refs/bahamas/latest"); err != nil {
			return "", err
		}
		id, err := r.command.run("rev-parse", "--verify", "refs/bahamas/latest^{commit}")
		if err != nil {
			return "", fmt.Errorf("%s is not a commit: %w", name, err)
		}
		return strings.TrimSpace(string(id)), nil
	}
	return "", fmt.Errorf("the source repository has no tag and no branch %q", ref)
}

// Tree returns the files of a commit. A commit that is missing is fetched first, unless the
// repository is a checkout.
func (r *Repo) Tree(commit string) (*Tree, error) {
	if err := CheckCommit(commit); err != nil {
		return nil, fmt.Errorf("the commit %w", err)
	}
	found, err := r.has(commit)
	if err == nil && !found && r.url != "" {
		// A ref keeps it from being removed as unused.
		err = r.fetch(commit + ":refs/bahamas/commits/" + commit)
		if err != nil {
			// Some servers only let one ask for what a branch or a tag points to.
			err = r.fetch("--prune", "+refs/heads/*:refs/bahamas/all/heads/*", "+refs/tags/*:refs/bahamas/all/tags/*")
		}
		if err == nil {
			found, err = r.has(commit)
		}
	}
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("the source repository does not have the commit %s", commit)
	}
	return r.list(commit)
}

// has reports whether the repository has the commit. Another object with this id is an error.
func (r *Repo) has(commit string) (bool, error) {
	out, err := r.command.runWith(commit+"\n", "cat-file", "--batch-check=%(objecttype)")
	if err != nil {
		return false, err
	}
	switch kind := strings.TrimSpace(string(out)); {
	case kind == "commit":
		return true, nil
	case strings.HasSuffix(kind, " missing"):
		return false, nil
	default:
		return false, fmt.Errorf("%s is a %s and not a commit", commit, kind)
	}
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
