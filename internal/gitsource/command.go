package gitsource

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var errNoGit = errors.New("git is needed to read a source, and it was not found")

// command runs git with some global arguments.
type command struct{ global []string }

// run runs a git command that has no reason to reach another machine, and lets it reach none. That
// matters in a partial clone: git would fetch a missing file there, with the program that the
// configuration of the clone names.
func (c command) run(args ...string) ([]byte, error) { return c.start(nil, "", args) }

// runWith is run with a standard input.
func (c command) runWith(input string, args ...string) ([]byte, error) {
	return c.start(nil, input, args)
}

// online runs a git command that may use the allowed protocols.
func (c command) online(args ...string) ([]byte, error) { return c.start(schemes, "", args) }

func (c command) start(protocols []string, input string, args []string) ([]byte, error) {
	cmd := exec.Command("git", append(c.global[:len(c.global):len(c.global)], args...)...)
	cmd.Env = environment(os.Environ(), protocols, isTerminal(os.Stdin))
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errNoGit
	} else if err != nil {
		message := strings.TrimSpace(withoutCredentials(stderr.String()))
		if message == "" {
			message = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s", args[0], message)
	}
	return stdout.Bytes(), nil
}

var credentials = regexp.MustCompile(`://[^/@\s]*@`)

// withoutCredentials removes what a user's own configuration may have put into a URL.
func withoutCredentials(s string) string { return credentials.ReplaceAllString(s, "://***@") }

// passedOn are the variables of git that say how a user reaches a server. All others that start
// with GIT_ are left out: many, such as GIT_DIR in a hook, would make git use another repository.
var passedOn = regexp.MustCompile(`^GIT_(SSH|SSH_COMMAND|SSH_VARIANT|ASKPASS|SSL_\w+|PROXY_\w+|HTTP_\w+|EXEC_PATH|` +
	`CONFIG_(GLOBAL|SYSTEM|NOSYSTEM|COUNT|KEY_\d+|VALUE_\d+))$`)

func environment(from, protocols []string, terminal bool) []string {
	var env []string
	for _, v := range from {
		name, _, _ := strings.Cut(strings.ToUpper(v), "=")
		if !strings.HasPrefix(name, "GIT_") || passedOn.MatchString(name) {
			env = append(env, v)
		}
	}
	env = append(env,
		"LC_ALL=C",
		"GIT_ALLOW_PROTOCOL="+strings.Join(protocols, ":"), // also counts for a redirect; empty allows none
		"GIT_NO_LAZY_FETCH=1",
		"GIT_NO_REPLACE_OBJECTS=1", // or a clone could show other files under the id of a commit
	)
	if !terminal {
		env = append(env, "GIT_TERMINAL_PROMPT=0")
	}
	return env
}

// isTerminal reports whether someone can answer a question. It takes other character devices for a
// terminal, except the null device; git then finds out itself that it cannot ask.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}
