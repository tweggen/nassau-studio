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
func (c command) run(args ...string) ([]byte, error) { return c.runWith("", args...) }

// runWith is run with a standard input.
func (c command) runWith(input string, args ...string) ([]byte, error) {
	out, _, err := c.start(nil, input, args)
	return out, err
}

// online runs a git command that may use the allowed protocols.
func (c command) online(args ...string) ([]byte, error) {
	out, _, err := c.start(schemes, "", args)
	return out, err
}

// start also returns what git says beside its output, such as a warning.
func (c command) start(protocols []string, input string, args []string) (out []byte, says string, err error) {
	cmd := exec.Command("git", append(c.global[:len(c.global):len(c.global)], args...)...)
	cmd.Env = environment(os.Environ(), protocols, isTerminal(os.Stdin))
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	says = strings.TrimSpace(withoutCredentials(stderr.String()))
	if errors.Is(err, exec.ErrNotFound) {
		return nil, "", errNoGit
	} else if err != nil {
		message := says
		if message == "" {
			message = err.Error()
		}
		return nil, "", &failed{fmt.Sprintf("git %s: %s", args[0], message), cmd.ProcessState.ExitCode()}
	}
	return stdout.Bytes(), says, nil
}

// failed is the error of a git that ran and did not end with 0.
type failed struct {
	message string
	code    int
}

func (f *failed) Error() string { return f.message }

var credentials = regexp.MustCompile(`://[^/@\s]*@`)

// withoutCredentials removes what a user's own configuration may have put into a URL.
func withoutCredentials(s string) string { return credentials.ReplaceAllString(s, "://***@") }

// noLazyFetch forbids what run forbids too, but only newer versions of git know it. Only tests change it.
var noLazyFetch = "1"

// passedOn are the variables of git that say how a user reaches a server. All others that start
// with GIT_ are left out: many, such as GIT_DIR in a hook, would make git use another repository.
var passedOn = regexp.MustCompile(`^GIT_(SSH|SSH_COMMAND|SSH_VARIANT|ASKPASS|SSL_\w+|PROXY_\w+|HTTP_\w+|EXEC_PATH|TERMINAL_PROMPT|` +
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
		"GIT_NO_LAZY_FETCH="+noLazyFetch,
		"GIT_NO_REPLACE_OBJECTS=1", // or a clone could show other files under the id of a commit
	)
	if !terminal {
		env = append(env, "GIT_TERMINAL_PROMPT=0")
	}
	return env
}
