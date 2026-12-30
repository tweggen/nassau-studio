package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/sshsig"
)

// The key that signs the releases stands in several places, because people look for it in several places.
// Whoever replaces it has to change them all.
func TestReleaseKey(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
	const signers = "release/signers"
	line := strings.TrimSuffix(read(signers), "\n")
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
		text := read(place.name)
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
