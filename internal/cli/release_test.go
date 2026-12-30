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
		{"docs/getting-started.md", key.Fingerprint()},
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

// The notes stay as they are after the release, so they link to the guide of that release.
func TestReleaseNotesLinkToTheTag(t *testing.T) {
	text := readRepositoryFile(t, ".github/workflows/release.yml")
	_, notes, ok := strings.Cut(text, "sed \"s|@TAG@|$TAG|\" > notes.md <<'NOTES'\n")
	notes, _, end := strings.Cut(notes, "\n          NOTES\n")
	if !ok || !end {
		t.Fatal("the workflow does not write the notes as this test knows it")
	}
	const link = "(https://github.com/tweggen/nassau-studio/blob/@TAG@/docs/releasing.md#checking-a-release)"
	if !strings.Contains(notes, link) || strings.Contains(notes, "/main/") {
		t.Errorf("the notes have to link to the guide at the tag, with %s:\n%s", link, notes)
	}
	if !strings.Contains(readRepositoryFile(t, "docs/releasing.md"), "\n## Checking a release\n") {
		t.Error("docs/releasing.md has no heading for the link in the notes")
	}
}

// The owner copies this block as a whole. Each step has to stop the ones after it.
func TestPublishingChecksTheDraft(t *testing.T) {
	var block string
	for _, b := range fence.FindAllStringSubmatch(readRepositoryFile(t, "docs/releasing.md"), -1) {
		if strings.Contains(b[2], "--draft=false") {
			block += b[2]
		}
	}
	steps := strings.Split(strings.TrimSpace(strings.ReplaceAll(block, "\\\n", "")), " &&\n")
	want := []string{ // what each step starts with
		"rm -rf ../last",
		`gh release download "$VERSION" --dir ../last`,
		`[ "$(ls -A ../last | wc -l)" -eq 8 ]`, // six binaries, the checksums and the signature
		"(cd ../last && sha256sum --check --strict SHA256SUMS)",
		"ssh-keygen -Y verify ",
		"cmp ../last/SHA256SUMS ../build/SHA256SUMS",
		`gh release edit "$VERSION" --draft=false`,
	}
	if len(steps) != len(want) {
		t.Fatalf("publishing has %d steps joined by &&, and this test knows %d:\n%s", len(steps), len(want), block)
	}
	for i, step := range steps {
		if step = strings.TrimSpace(step); !strings.HasPrefix(step, want[i]) || strings.ContainsAny(step, "\n;") || strings.Contains(step, "||") {
			t.Errorf("step %d of publishing is %q; it has to be one command that starts with %q", i+1, step, want[i])
		}
	}
}

// These blocks have a path to fill in. Without it, the command has to stop and not use an empty one.
func TestPathsToFillIn(t *testing.T) {
	for name, line := range map[string]string{
		"docs/writing-an-adapter.md": `ssh-keygen -t ed25519 -C "beacon packages" -f "${KEY:?}"`,
		"docs/releasing.md":          `cmp "${SIGNERS:?}" ../nassau-studio/release/signers && echo "The same key."`,
	} {
		if !strings.Contains(readRepositoryFile(t, name), ">\n"+line+"\n```\n") {
			t.Errorf("%s has to have this line after the one with the path: %s", name, line)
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
