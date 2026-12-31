package gitsource

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemotePath(t *testing.T) {
	for address, want := range map[string]string{
		"https://example.com/example/project.git":            "example/project",
		"https://example.com/example/project":                "example/project",
		"https://example.com:8443/example/project/":          "example/project",
		"https://example.com/group/part/project.git/":        "group/part/project",
		"https://example.com/project.git":                    "project",
		"https://someone:t0ken@example.com/example/project":  "example/project",
		"https://t0ken@example.com/example/.github.git":      "example/.github",
		"ssh://git@example.com/example/project.git":          "example/project",
		"ssh://git@example.com:2222/example/project":         "example/project",
		"git@example.com:example/project.git":                "example/project",
		"example.com:/example/project":                       "example/project",
		"someone:t0ken@example.com:example/project.git":      "", // the host ends at the first colon
		"https://someone:t0/ken@example.com/example/project": "",
		"https://example.com/example/project?token=t0ken":    "",
		"https://example.com/example/project#t0ken":          "",
		"https://example.com/example/$(touch)":               "",
		"https://example.com/-o/project":                     "",
		"https://example.com/example/../project":             "",
		"https://example.com/example//project":               "",
		"https://example.com/.":                              "",
		"https://example.com/.git":                           "",
		"https://example.com":                                "",
		"https:///example/project":                           "",
		"http://example.com/example/project":                 "",
		"git://example.com/example/project":                  "",
		"file:///example/project":                            "",
		"ext::sh -c x":                                       "",
		"/srv/example/project":                               "",
		"../example/project":                                 "",
		"./a:b/project":                                      "",
		"C:/example/project":                                 "",
		`C:\example\project`:                                 "",
		"":                                                   "",
	} {
		got, ok := remotePath(address)
		if ok != (want != "") || ok && got != want {
			t.Errorf("%s gives %q, %v, want %q", address, got, ok, want)
		}
	}
}

func TestCheckoutKnowsItsOrigin(t *testing.T) {
	r := newRepo(t)
	c, err := Checkout(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	if path, err := c.RemotePath(); err == nil {
		t.Errorf("without a remote, the path is %q", path)
	}
	r.git("remote", "add", "origin", "/srv/t0ken")
	if _, err := c.RemotePath(); err == nil || strings.Contains(err.Error(), "t0ken") {
		t.Errorf("a directory as the remote: %v", err)
	}
	r.git("remote", "set-url", "origin", "https://someone:t0ken@example.com/example/project.git")
	if path, err := c.RemotePath(); err != nil || path != "example/project" {
		t.Errorf("the path is %q, %v", path, err)
	}
	// The short form that a user has configured counts as what it stands for.
	r.git("config", "url.https://example.com/.insteadOf", "ex:")
	r.git("remote", "set-url", "origin", "ex:other/project")
	if path, err := c.RemotePath(); err != nil || path != "other/project" {
		t.Errorf("the path is %q, %v", path, err)
	}

	if branch, err := c.DefaultBranch(); err == nil {
		t.Errorf("without the ref, the branch is %q", branch)
	}
	for ref, want := range map[string]string{
		"refs/remotes/origin/master":     "master",
		"refs/remotes/origin/team/trunk": "team/trunk",
		"refs/remotes/origin/a$(touch)":  "", // the server chooses the name, and it gets into commands
		"refs/remotes/origin/a;b":        "",
		"refs/heads/master":              "",
	} {
		r.git("symbolic-ref", "refs/remotes/origin/HEAD", ref)
		if branch, err := c.DefaultBranch(); branch != want || (err == nil) != (want != "") {
			t.Errorf("%s gives %q, %v", ref, branch, err)
		}
	}
}

func TestIsRoot(t *testing.T) {
	r := newRepo(t)
	below := filepath.Join(r.dir, "below")
	if err := os.Mkdir(below, 0o755); err != nil {
		t.Fatal(err)
	}
	bare := t.TempDir()
	r.git("init", "--quiet", "--bare", bare)
	for dir, want := range map[string]bool{r.dir: true, below: false, bare: false, filepath.Join(r.dir, ".git"): false} {
		c, err := Checkout(dir)
		if err != nil {
			t.Fatal(err)
		}
		if root, err := c.IsRoot(); err != nil || root != want {
			t.Errorf("%s: %v, %v, want %v", dir, root, err, want)
		}
	}
}
