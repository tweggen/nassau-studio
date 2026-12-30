package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/sshsig"
)

func readRepositoryFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// The key that signs the releases stands in several places, because people look for it in several places.
// Whoever replaces it has to change them all.
func TestReleaseKey(t *testing.T) {
	const signers = "release/signers"
	line := strings.TrimSuffix(readRepositoryFile(t, signers), "\n")
	public, ok := strings.CutPrefix(line, `bahamas namespaces="bahamas-release" `)
	key, err := sshsig.ParseKey(public)
	if !ok || err != nil || strings.Contains(line, "\n") {
		t.Fatalf("%s has to be one line with the principal bahamas, the namespace bahamas-release and a key: %q, %v", signers, line, err)
	}

	keys := regexp.MustCompile(`ssh-ed25519 [0-9A-Za-z+/=]+`)
	prints := regexp.MustCompile(`SHA256:[0-9A-Za-z+/]{43}`)
	for _, place := range []struct{ name, needs string }{
		{".github/workflows/release.yml", public}, // the notes of the release
		{"docs/getting-started.md", "echo '" + line + "' > signers"},
		{"docs/releasing.md", key.Fingerprint()},
	} {
		text := readRepositoryFile(t, place.name)
		if !strings.Contains(text, place.needs) {
			t.Errorf("%s does not contain what belongs to the key in %s: %s", place.name, signers, place.needs)
		}
		for _, other := range keys.FindAllString(text, -1) {
			if other != public {
				t.Errorf("%s has another key than %s: %s", place.name, signers, other)
			}
		}
		for _, other := range prints.FindAllString(text, -1) {
			if other != key.Fingerprint() {
				t.Errorf("%s has another fingerprint than the key in %s, which has %s: %s", place.name, signers, key.Fingerprint(), other)
			}
		}
	}
}

// Nobody but the owner publishes, so the workflow only makes a draft.
func TestReleaseWorkflowMakesADraft(t *testing.T) {
	text := readRepositoryFile(t, ".github/workflows/release.yml")
	creates := regexp.MustCompile(`(?m)^ *gh release create .*$`).FindAllString(text, -1)
	if len(creates) != 1 || !slices.Contains(strings.Fields(creates[0]), "--draft") {
		t.Errorf("the workflow has to create one release, with --draft: %q", creates)
	}
	for _, publishes := range []string{"--draft=", "gh release edit"} {
		if strings.Contains(text, publishes) {
			t.Errorf("the workflow contains %q, which can publish a release", publishes)
		}
	}
}

// Another principal or namespace than in release/signers would refuse every release.
func TestReleaseVerifyCommands(t *testing.T) {
	verify := regexp.MustCompile(`ssh-keygen -Y verify[^\n]*`)
	for name, files := range map[string][]string{ // the files with the key, in the order of the commands
		"docs/getting-started.md": {"signers"},
		"docs/releasing.md":       {"release/signers", "release/signers", "../nassau-studio/release/signers"},
	} {
		commands := verify.FindAllString(readRepositoryFile(t, name), -1)
		if len(commands) != len(files) {
			t.Errorf("%s has %d commands that verify, and this test knows %d: %q", name, len(commands), len(files), commands)
			continue
		}
		for i, command := range commands {
			if want := "ssh-keygen -Y verify -f " + files[i] + " -I bahamas -n bahamas-release "; !strings.HasPrefix(command, want) {
				t.Errorf("%s: %q has to start with %q", name, command, want)
			}
		}
	}
}
