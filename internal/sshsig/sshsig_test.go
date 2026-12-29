package sshsig

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/sshsig/sshsigtest"
)

const namespace = "bahamas-package"

func mustParse(t testing.TB, line string) Key {
	t.Helper()
	key, err := ParseKey(line)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// checkError compares the beginning of an error; an empty want stands for none.
func checkError(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" && err != nil || want != "" && (err == nil || !strings.HasPrefix(err.Error(), want)) {
		t.Errorf("error is %v, want %q", err, want)
	}
}

// fixture returns what the real ssh-keygen made. Its private key does not exist any more. To replace it:
//
//	ssh-keygen -t ed25519 -N "" -f key
//	ssh-keygen -Y sign -n bahamas-package -O hashalg=sha512 -f key < text > sha512.sig
//	ssh-keygen -Y sign -n bahamas-package -O hashalg=sha256 -f key < text > sha256.sig
func fixture(t testing.TB) (key Key, text []byte, signatures map[string][]byte) {
	t.Helper()
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	key = mustParse(t, strings.TrimSpace(string(read("key.pub"))))
	return key, read("text"), map[string][]byte{"sha512": read("sha512.sig"), "sha256": read("sha256.sig")}
}

func TestFixture(t *testing.T) {
	key, text, signatures := fixture(t)
	for hash, s := range signatures {
		if err := Verify(key, namespace, text, s); err != nil {
			t.Errorf("%s: %v", hash, err)
		}
		if err := Verify(key, namespace, append(text, '\n'), s); !errors.Is(err, ErrOtherText) {
			t.Errorf("%s with another text: %v", hash, err)
		}
	}
	// What ssh-keygen -l printed for key.pub.
	if got := key.Fingerprint(); got != "SHA256:lgkxORiqJCiYgdVFEWs6Ge460VJ6stFXZig93bEpExc" {
		t.Errorf("the fingerprint is %s", got)
	}
}

// What this package accepts, ssh-keygen accepts too, and the other way round for what ssh-keygen makes.
func TestSSHKeygen(t *testing.T) {
	program, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("there is no ssh-keygen here")
	}
	dir := t.TempDir()
	keygen := func(stdin string, args ...string) (string, error) {
		cmd := exec.Command(program, args...)
		cmd.Dir, cmd.Stdin = dir, strings.NewReader(stdin)
		// It would ask an agent for the key. The keys there are none of this test's business.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "SSH_AUTH_SOCK=") })
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			return "", errors.New(err.Error() + ": " + stderr.String())
		}
		return stdout.String(), nil
	}
	must := func(stdin string, args ...string) string {
		t.Helper()
		out, err := keygen(stdin, args...)
		if err != nil {
			t.Fatalf("ssh-keygen %s: %v", args, err)
		}
		return out
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	must("", "-q", "-t", "ed25519", "-N", "", "-C", "test", "-f", "key")
	public, err := os.ReadFile(filepath.Join(dir, "key.pub"))
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(string(public))
	key := mustParse(t, line)
	if out := must("", "-l", "-f", "key.pub"); !strings.Contains(out, " "+key.Fingerprint()+" ") {
		t.Errorf("the fingerprint is %s, and ssh-keygen prints %s", key.Fingerprint(), out)
	}

	const text = "a text\nto sign\n"
	mine := sshsigtest.New()
	type signed struct {
		line string
		sig  []byte
	}
	cases := map[string]signed{"made by sshsigtest": {mine.PublicKey(), mine.Sign(namespace, text)}}
	for _, hash := range []string{"sha512", "sha256"} {
		sig := []byte(must(text, "-q", "-Y", "sign", "-n", namespace, "-O", "hashalg="+hash, "-f", "key"))
		cases[hash] = signed{line, sig}
		body, _ := bytes.CutPrefix(sig, []byte(begin))
		body, _ = bytes.CutSuffix(body, []byte(end))
		cases[hash+" on one line"] = signed{line, []byte(begin + strings.ReplaceAll(string(body), "\n", "") + "\n" + end)}
	}
	for name, s := range cases {
		write("signers", []byte("somebody "+s.line+"\n"))
		write("sig", s.sig)
		for given, valid := range map[string]bool{text: true, text + "more": false} {
			_, theirs := keygen(given, "-Y", "verify", "-f", "signers", "-I", "somebody", "-n", namespace, "-s", "sig")
			ours := Verify(mustParse(t, s.line), namespace, []byte(given), s.sig)
			if (theirs == nil) != valid || (ours == nil) != valid {
				t.Errorf("%s, text %q: ssh-keygen says %v, and this package %v", name, given, theirs, ours)
			}
		}
	}
}

func TestParseKey(t *testing.T) {
	blob := func(fields ...string) string {
		var b [][]byte
		for _, f := range fields {
			b = append(b, []byte(f))
		}
		return base64.StdEncoding.EncodeToString(sshsigtest.Fields(b...))
	}
	value := strings.Repeat("k", 32)
	good := blob("ssh-ed25519", value)
	const (
		noKey   = "this is not a public key; give the key itself and not the name of its file"
		private = "this is a private key"
		control = "a public key is one line without control characters"
		damaged = "the public key is damaged: "
	)
	for _, tt := range []struct{ name, line, want string }{
		{"no comment", "ssh-ed25519 " + good, ""},
		{"comment", "ssh-ed25519 " + good + " somebody at work", ""},
		{"empty comment", "ssh-ed25519 " + good + " ", ""},

		{"empty", "", noKey},
		{"path", "/home/somebody/keys/signing.pub", noKey},
		{"path with a blank", `C:\Users\Some Body\signing.pub`, noKey},
		{"only the type", "ssh-ed25519", noKey},
		{"only the base64", good, noKey},
		{"something else", "correct horse battery staple", noKey},
		{"blank in front", " ssh-ed25519 " + good, noKey},
		{"two blanks", "ssh-ed25519  " + good, noKey},
		{"options in front", "cert-authority ssh-ed25519 " + good, noKey},
		{"private key", "-----BEGIN OPENSSH PRIVATE KEY-----\nc2VjcmV0\n-----END OPENSSH PRIVATE KEY-----\n", private},
		{"private key on one line", "-----BEGIN PRIVATE KEY----- c2VjcmV0", private},

		{"line end", "ssh-ed25519 " + good + "\n", control},
		{"two keys", "ssh-ed25519 " + good + "\nssh-ed25519 " + good, control},
		{"carriage return in the base64", "ssh-ed25519 " + good[:20] + "\r" + good[20:], control},
		{"tab", "ssh-ed25519\t" + good, control},
		{"comment turned around", "ssh-ed25519 " + good + " a\u202eb", control},

		{"RSA", "ssh-rsa " + blob("ssh-rsa", "e", "n"), "the key has the type ssh-rsa; only ssh-ed25519 is supported"},
		{"hardware token", "sk-ssh-ed25519@openssh.com " + blob("sk-ssh-ed25519@openssh.com", value, "ssh:"), "the key has the type sk-ssh-ed25519@openssh.com; only"},
		{"other type inside", "ssh-ed25519 " + blob("ssh-ed448\u202e", value), damaged + `it has the type "ssh-ed448\u202e"; only ssh-ed25519`},
		{"no base64", "ssh-ed25519 " + good[:20] + "!" + good[21:], damaged + "its base64 is not valid"},
		{"cut-off base64", "ssh-ed25519 " + good[:len(good)-1], damaged + "its base64 is not valid"},
		{"bits after the end", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAAB==", damaged + "its base64 is not valid"},
		{"cut-off value", "ssh-ed25519 " + good[:len(good)-4], damaged + "it is cut off"},
		{"short value", "ssh-ed25519 " + blob("ssh-ed25519", value[1:]), damaged + "it has 31 bytes instead of 32"},
		{"long value", "ssh-ed25519 " + blob("ssh-ed25519", value+"k"), damaged + "it has 33 bytes instead of 32"},
		{"something after the value", "ssh-ed25519 " + blob("ssh-ed25519", value, ""), damaged + "it has something after its last field"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			key, err := ParseKey(tt.line)
			checkError(t, err, tt.want)
			if (key == Key{}) != (err != nil) {
				t.Errorf("the key is %v and the error %v", key, err)
			}
			if err == nil {
				return
			}
			for _, part := range []string{tt.line, good[24:], "c2VjcmV0", "somebody", "Some Body", "horse"} {
				if part != "" && strings.Contains(err.Error(), part) && part != "ssh-ed25519" {
					t.Errorf("the error repeats %q: %v", part, err)
				}
			}
		})
	}
}

func TestVerify(t *testing.T) {
	const text = "text\n"
	signer, other := sshsigtest.New(), sshsigtest.New()
	key := mustParse(t, signer.PublicKey())
	good := signer.Blob(namespace, "", "sha512", text)
	armor := func(blob []byte) string { return string(sshsigtest.Armor(blob)) }
	replace := func(old, new string) string {
		if !bytes.Contains(good, []byte(old)) {
			t.Fatalf("there is no %q in the signature", old)
		}
		return armor(bytes.Replace(good, []byte(old), []byte(new), 1))
	}
	// field returns the good signature with another key, field 0, or another signature proper, field 4.
	field := func(n int, blob []byte) string {
		r := reader{rest: good[len(magic)+4:]}
		var fields [][]byte
		for range 5 {
			fields = append(fields, r.string())
		}
		fields[n] = blob
		return armor(append([]byte("SSHSIG\x00\x00\x00\x01"), sshsigtest.Fields(fields...)...))
	}
	b := func(s string) []byte { return []byte(s) }
	raw := good[len(good)-64:]
	sig := armor(good)
	const (
		first    = "is not an SSH signature: its first line has to be -----BEGIN SSH SIGNATURE-----"
		last     = "is not an SSH signature: it has to end with the line -----END SSH SIGNATURE-----"
		noBase64 = "is damaged: between its first and its last line there is something other than base64"
	)
	for _, tt := range []struct{ name, sig, want string }{
		{"valid", sig, ""},
		{"valid with sha256", armor(signer.Blob(namespace, "", "sha256", text)), ""},
		{"another key", string(other.Sign(namespace, text)), "is by the key " + mustParse(t, other.PublicKey()).Fingerprint() + ", and not by the expected " + key.Fingerprint()},
		{"another text", string(signer.Sign(namespace, text+"\n")), "is not a signature of this text"},
		{"another namespace", string(signer.Sign("file\u202e\x1b", text)), `is for the namespace "file\u202e\x1b", and not for "bahamas-package"`},
		{"no namespace", string(signer.Sign("", text)), `is for the namespace "", and not for`},
		{"sha384", armor(signer.Blob(namespace, "", "sha384", text)), `uses the hash "sha384"; only sha512 and sha256`},
		{"other hash than signed", replace("sha512", "sha256"), "is not a signature of this text"},
		{"reserved field", armor(signer.Blob(namespace, "x", "sha512", text)), "has something in the reserved field"},
		{"version 0", replace("SSHSIG\x00\x00\x00\x01", "SSHSIG\x00\x00\x00\x00"), "has version 0 of the format; only 1"},
		{"version 2", replace("SSHSIG\x00\x00\x00\x01", "SSHSIG\x00\x00\x00\x02"), "has version 2 of the format; only 1"},
		{"no magic", replace("SSHSIG", "SSHSIH"), "is damaged: its content does not start with SSHSIG"},
		{"something after the last field", armor(append(slices.Clone(good), 0)), "is damaged: it has something after its last field"},

		{"key of another type", field(0, sshsigtest.Fields(b("sk-ssh-ed25519@openssh.com"), raw[:32], b("ssh:"))), `cannot be used: its key has the type "sk-ssh-ed25519@openssh.com"; only`},
		{"something after the key", field(0, sshsigtest.Fields(b(keyType), raw[:32], nil)), "cannot be used: its key has something after its last field"},
		{"short key", field(0, sshsigtest.Fields(b(keyType), raw[:31])), "cannot be used: its key has 31 bytes instead of 32"},
		{"empty key", field(0, nil), "cannot be used: its key is cut off"},
		{"signature of another type", field(4, sshsigtest.Fields(b("ssh-rsa"), raw)), `cannot be used: its signature has the type "ssh-rsa"; only`},
		{"something after the signature", field(4, sshsigtest.Fields(b(keyType), raw, nil)), "cannot be used: its signature has something after its last field"},
		{"short signature", field(4, sshsigtest.Fields(b(keyType), raw[:63])), "cannot be used: its signature has 63 bytes instead of 64"},
		{"empty signature", field(4, nil), "cannot be used: its signature is cut off"},

		{"empty file", "", first},
		{"text in front", "x" + sig, first},
		{"line in front", "\n" + sig, first},
		{"byte order mark", "\ufeff" + sig, first},
		{"text after the first line", strings.Replace(sig, begin, strings.TrimSpace(begin)+" \n", 1), first},
		{"other first line", strings.Replace(sig, "BEGIN SSH", "BEGIN PGP", 1), first},
		{"line behind", sig + "\n", last},
		{"text behind", sig + "x", last},
		{"no line end", strings.TrimSuffix(sig, "\n"), last},
		{"no last line", strings.TrimSuffix(sig, end), last},
		{"last line in the middle of another", strings.Replace(sig, "\n"+end, end, 1), last},
		{"nothing between", begin + end, last},
		{"only an empty line between", begin + "\n" + end, "is not an SSH signature: it has an empty line"},
		{"empty line", strings.Replace(sig, begin, begin+"\n", 1), "is not an SSH signature: it has an empty line"},
		{"CRLF", strings.ReplaceAll(sig, "\n", "\r\n"), "contains a carriage return"},
		{"carriage return in the base64", sig[:50] + "\r" + sig[50:], "contains a carriage return"},
		{"blank in the base64", sig[:50] + " " + sig[50:], noBase64},
		{"comment", strings.Replace(sig, begin, begin+"Comment: x\n", 1), noBase64},
		{"two signatures", sig + sig, noBase64},
		{"no padding", begin + strings.TrimRight(base64.StdEncoding.EncodeToString(append(slices.Clone(good), 0, 0)), "=") + "\n" + end, noBase64},
		{"too long", begin + strings.Repeat("A", maxSize) + "\n" + end, "is not an SSH signature: it has more than 4096 bytes"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkError(t, Verify(key, namespace, []byte(text), []byte(tt.sig)), tt.want)
		})
	}
	if err := Verify(Key{}, namespace, []byte(text), []byte(sig)); err == nil {
		t.Error("a signature fits no key at all")
	}
	if err := Verify(key, "", []byte(text), signer.Sign("", text)); err == nil {
		t.Error("a signature without a namespace is accepted")
	}
}

// Bits that base64 does not use could hide something.
func TestUnusedBits(t *testing.T) {
	key, text, signatures := fixture(t)
	sig := string(signatures["sha512"])
	if strings.Count(sig, "wc=\n") != 1 {
		t.Fatal("the fixture does not end in wc=")
	}
	if err := Verify(key, namespace, text, []byte(strings.Replace(sig, "wc=\n", "wd=\n", 1))); err == nil {
		t.Error("another last character is accepted")
	}
}

// No damage is accepted, and none leads to a panic or takes much memory.
func TestDamaged(t *testing.T) {
	key, text, signatures := fixture(t)
	good := signatures["sha512"]
	blob, err := dearmor(good)
	if err != nil {
		t.Fatal(err)
	}
	refuse := func(what string, at int, armored []byte) {
		t.Helper()
		if Verify(key, namespace, text, armored) == nil {
			t.Errorf("%s at %d is accepted", what, at)
		}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	tries := 0
	for _, whole := range []struct {
		name string
		data []byte
		wrap func([]byte) []byte
	}{
		{"file", good, func(b []byte) []byte { return b }},
		{"content", blob, sshsigtest.Armor},
	} {
		for i := range whole.data {
			refuse(whole.name+" cut off", i, whole.wrap(whole.data[:i]))
			for _, mask := range []byte{0x01, 0x20, 0x80, 0xff} {
				changed := slices.Clone(whole.data)
				changed[i] ^= mask
				refuse(whole.name+" changed", i, whole.wrap(changed))
				tries++
			}
			refuse(whole.name+" with a byte more", i, whole.wrap(slices.Insert(slices.Clone(whole.data), i, whole.data[i])))
			tries += 2
		}
	}
	// Every place, so also each length.
	for i := range len(blob) - 3 {
		for _, n := range []uint32{0, 1, uint32(len(blob)), 1 << 24, 1<<31 - 1, 1 << 31, 1<<32 - 1} {
			changed := slices.Clone(blob)
			binary.BigEndian.PutUint32(changed[i:], n)
			if !bytes.Equal(changed, blob) {
				refuse("length", i, sshsigtest.Armor(changed))
				tries++
			}
		}
	}
	runtime.ReadMemStats(&after)
	if each := (after.TotalAlloc - before.TotalAlloc) / uint64(tries); each > 1<<14 {
		t.Errorf("one try takes %d bytes on average", each)
	}
}

// Whatever the file is, it is refused unless it has the same content as one of the two that ssh-keygen made.
func FuzzVerify(f *testing.F) {
	key, text, signatures := fixture(f)
	valid := map[string]bool{}
	for _, s := range signatures {
		blob, err := dearmor(s)
		if err != nil {
			f.Fatal(err)
		}
		valid[string(blob)] = true
		f.Add(s, false)
		f.Add(blob, true)
		f.Add(blob[:len(blob)/2], true)
		f.Add(append(slices.Clone(blob), 0), true)
	}
	f.Add([]byte(begin+end), false)
	f.Add([]byte("ssh-ed25519 "+base64.StdEncoding.EncodeToString([]byte(key.blob))+" comment"), false)
	f.Add([]byte("SSHSIG\x00\x00\x00\x01\xff\xff\xff\xff"), true)
	f.Fuzz(func(t *testing.T, data []byte, armor bool) {
		if k, err := ParseKey(string(data)); (err == nil) != (len(k.blob) == 51) {
			t.Errorf("the key has %d bytes, and the error is %v", len(k.blob), err)
		}
		if armor {
			data = sshsigtest.Armor(data)
		}
		if Verify(key, namespace, text, data) != nil {
			return
		}
		if blob, err := dearmor(data); err != nil || !valid[string(blob)] {
			t.Errorf("another signature is accepted: %q", data)
		}
	})
}
