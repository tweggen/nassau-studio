// Package sshsig verifies the signatures that ssh-keygen -Y sign makes, for keys of the type
// ssh-ed25519. The format is described in PROTOCOL.sshsig of OpenSSH. This package accepts less than
// ssh-keygen does: a signature is checked in, so nothing may hide in it.
package sshsig

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"go.nassau-records.de/bahamas/internal/syntax"
)

const (
	keyType = "ssh-ed25519"
	magic   = "SSHSIG"
	version = 1

	begin = "-----BEGIN SSH SIGNATURE-----\n"
	end   = "-----END SSH SIGNATURE-----\n"

	// The longest file that is read as a signature. One of ssh-keygen has about 300 bytes.
	maxSize = 4096
)

// ErrOtherText is the error if everything but the signature itself is as expected: it was made for another
// text, or it was changed.
var ErrOtherText = errors.New("is not a signature of this text")

// ErrPrivate is the error if a private key is given in place of a public one.
var ErrPrivate = errors.New("this is a private key, which nobody else may see; give the public key, which is in the .pub file")

// IsPrivate reports whether a text has a private key in it, in any of the forms that ssh-keygen writes.
func IsPrivate(s string) bool { return strings.Contains(s, "PRIVATE KEY-----") }

// Key is a public key. The zero value is none, and no signature fits it.
type Key struct {
	blob string // as SSH encodes it
}

// The beginning of a public key: its type and its base64, which begins with the length of the type.
var publicKey = regexp.MustCompile(`^([a-z0-9@.-]{1,64}) (AAAA[^ ]*)( |$)`)

// ParseKey reads a public key in the form of a .pub file: the type, base64 and maybe a comment. The error
// never repeats s, because it can be something secret that was given by mistake.
func ParseKey(s string) (Key, error) {
	if IsPrivate(s) {
		return Key{}, ErrPrivate
	}
	if strings.ContainsFunc(s, func(r rune) bool { return r == '\n' || r == '\t' || syntax.Misleads(r) }) {
		return Key{}, errors.New("a public key is one line without control characters")
	}
	parts := publicKey.FindStringSubmatch(s)
	if parts == nil {
		return Key{}, fmt.Errorf(`this is not a public key; give the key itself and not the name of its file, such as "%s AAAA…"`, keyType)
	}
	if parts[1] != keyType {
		return Key{}, fmt.Errorf("the key has the type %s; only %s is supported", parts[1], keyType)
	}
	blob, err := base64.StdEncoding.Strict().DecodeString(parts[2])
	if err != nil {
		return Key{}, errors.New("the public key is damaged: its base64 is not valid")
	}
	if _, err := split(blob, ed25519.PublicKeySize); err != nil {
		return Key{}, fmt.Errorf("the public key is damaged: it %w", err)
	}
	return Key{string(blob)}, nil
}

// Fingerprint returns what ssh-keygen -l prints for the key.
func (k Key) Fingerprint() string {
	sum := sha256.Sum256([]byte(k.blob))
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
}

// Verify reports why armored is not a signature of message by key for the namespace. The error is
// worded to follow the name of the file. What it repeats of the file is quoted.
func Verify(key Key, namespace string, message, armored []byte) error {
	blob, err := dearmor(armored)
	if err != nil {
		return err
	}
	s, err := parse(blob)
	if err != nil {
		return err
	}
	if s.key != key {
		return fmt.Errorf("is by the key %s, and not by the expected %s", s.key.Fingerprint(), key.Fingerprint())
	}
	if s.namespace == "" || s.namespace != namespace {
		return fmt.Errorf("is for the namespace %q, and not for %q", s.namespace, namespace)
	}
	var digest []byte
	switch s.hash {
	case "sha256":
		sum := sha256.Sum256(message)
		digest = sum[:]
	case "sha512":
		sum := sha512.Sum512(message)
		digest = sum[:]
	default:
		return fmt.Errorf("uses the hash %q; only sha512 and sha256 are supported", s.hash)
	}
	signed := []byte(magic)
	for _, field := range [][]byte{[]byte(s.namespace), nil, []byte(s.hash), digest} {
		signed = binary.BigEndian.AppendUint32(signed, uint32(len(field)))
		signed = append(signed, field...)
	}
	if !ed25519.Verify(s.public, signed, s.signature) {
		return ErrOtherText
	}
	return nil
}

// dearmor returns the bytes between the first and the last line. There is only one way to write them,
// apart from the length of the lines.
func dearmor(armored []byte) ([]byte, error) {
	if len(armored) > maxSize {
		return nil, fmt.Errorf("is not an SSH signature: it has more than %d bytes", maxSize)
	}
	text := string(armored)
	if strings.Contains(text, "\r") {
		return nil, errors.New("contains a carriage return; lines have to end with LF alone")
	}
	body, ok := strings.CutPrefix(text, begin)
	if !ok {
		return nil, fmt.Errorf("is not an SSH signature: its first line has to be %s", strings.TrimSpace(begin))
	}
	body, ok = strings.CutSuffix(body, "\n"+end)
	if !ok {
		return nil, fmt.Errorf("is not an SSH signature: it has to end with the line %s", strings.TrimSpace(end))
	}
	lines := strings.Split(body, "\n")
	for _, line := range lines {
		if line == "" {
			return nil, errors.New("is not an SSH signature: it has an empty line")
		}
	}
	blob, err := base64.StdEncoding.Strict().DecodeString(strings.Join(lines, ""))
	if err != nil {
		return nil, errors.New("is damaged: between its first and its last line there is something other than base64")
	}
	return blob, nil
}

type signature struct {
	key       Key
	public    ed25519.PublicKey
	namespace string
	hash      string
	signature []byte
}

func parse(blob []byte) (*signature, error) {
	rest, ok := bytes.CutPrefix(blob, []byte(magic))
	if !ok {
		return nil, fmt.Errorf("is damaged: its content does not start with %s", magic)
	}
	r := reader{rest: rest}
	if v := r.uint32(); r.err == nil && v != version {
		return nil, fmt.Errorf("has version %d of the format; only %d is supported", v, version)
	}
	key, namespace, reserved, hash, sig := r.string(), r.string(), r.string(), r.string(), r.string()
	if err := r.end(); err != nil {
		return nil, fmt.Errorf("is damaged: it %w", err)
	}
	public, err := split(key, ed25519.PublicKeySize)
	if err != nil {
		return nil, fmt.Errorf("cannot be used: its key %w", err)
	}
	if len(reserved) > 0 {
		return nil, errors.New("has something in the reserved field, which has to be empty")
	}
	raw, err := split(sig, ed25519.SignatureSize)
	if err != nil {
		return nil, fmt.Errorf("cannot be used: its signature %w", err)
	}
	return &signature{Key{string(key)}, public, string(namespace), string(hash), raw}, nil
}

// split returns the value in a public key or a signature, which both are a type and a value of a fixed size.
func split(blob []byte, size int) ([]byte, error) {
	r := reader{rest: blob}
	kind := r.string()
	if r.err == nil && string(kind) != keyType {
		return nil, fmt.Errorf("has the type %q; only %s is supported", kind, keyType)
	}
	value := r.string()
	if err := r.end(); err != nil {
		return nil, err
	}
	if len(value) != size {
		return nil, fmt.Errorf("has %d bytes instead of %d", len(value), size)
	}
	return value, nil
}

// reader reads the encoding of RFC 4251. After an error it returns nothing more. A string is a part of
// what is read and not a copy, so a wrong length cannot make it allocate anything.
type reader struct {
	rest []byte
	err  error
}

func (r *reader) take(n uint64) []byte {
	if r.err == nil && n > uint64(len(r.rest)) {
		r.err = errors.New("is cut off, or a length in it is wrong")
	}
	if r.err != nil {
		return nil
	}
	taken := r.rest[:n:n]
	r.rest = r.rest[n:]
	return taken
}

func (r *reader) uint32() uint32 {
	b := r.take(4)
	if b == nil {
		return 0
	}
	return binary.BigEndian.Uint32(b)
}

func (r *reader) string() []byte { return r.take(uint64(r.uint32())) }

// end reports the first error, or that something is left.
func (r *reader) end() error {
	if r.err == nil && len(r.rest) > 0 {
		return errors.New("has something after its last field")
	}
	return r.err
}
