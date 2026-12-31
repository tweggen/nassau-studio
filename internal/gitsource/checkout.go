package gitsource

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"
)

// IsRoot reports whether the directory of a checkout is its root, and not one below it or a repository
// without files.
func (r *Repo) IsRoot() (bool, error) {
	out, err := r.command.run("rev-parse", "--is-inside-work-tree", "--show-prefix")
	return strings.TrimSpace(string(out)) == "true", err
}

// RemotePath returns the path in the address of the remote origin, such as "example/project". The address
// can contain a token, so no error repeats a part of it.
func (r *Repo) RemotePath() (string, error) {
	out, err := r.command.run("remote", "get-url", "origin")
	if err != nil {
		return "", errors.New("there is no remote origin")
	}
	path, ok := remotePath(strings.TrimSuffix(string(out), "\n"))
	if !ok {
		return "", errors.New("the remote origin has no address with https:// or SSH and a plain path")
	}
	return path, nil
}

// DefaultBranch returns the branch that was the default one of the remote origin when it was cloned.
func (r *Repo) DefaultBranch() (string, error) {
	const refs = "refs/remotes/origin/"
	out, err := r.command.run("symbolic-ref", "--quiet", refs+"HEAD")
	branch, ok := strings.CutPrefix(strings.TrimSuffix(string(out), "\n"), refs)
	if err != nil || !ok || !isPlain(branch) {
		return "", errors.New("refs/remotes/origin/HEAD names no branch with a plain name; git remote set-head origin --auto sets it")
	}
	return branch, nil
}

// remotePath takes the path out of an address: https://host/path, ssh://host/path or host:path. All of
// what stands before the path is dropped, and a path with an @ is not plain, so no user name and no
// password gets through.
func remotePath(address string) (string, bool) {
	scheme, rest, ok := strings.Cut(address, "://")
	var host, path string
	switch {
	case ok && (scheme == "https" || scheme == "ssh"):
		host, path, _ = strings.Cut(rest, "/")
	case !ok:
		host, path, _ = strings.Cut(address, ":")
		if len(host) == 1 || strings.Contains(host, "/") {
			return "", false // C:/project or ./a:b, a directory on this machine
		}
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	return path, host != "" && isPlain(path)
}

var plainPath = regexp.MustCompile(`^[A-Za-z0-9._][A-Za-z0-9._/-]*$`).MatchString

// isPlain reports whether a path or a branch can stand in a command as it is. The server chooses the name
// of its default branch, and git allows characters there that a shell runs.
func isPlain(s string) bool { return plainPath(s) && s != "." && fs.ValidPath(s) }
