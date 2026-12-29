// Package sshsigtest makes keys and signatures for tests, so that none has to be checked in and tests do
// not need ssh-keygen. It is not for signing anything real.
package sshsigtest

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
)

const keyType = "ssh-ed25519"

// Signer has a key that lives as long as the test.
type Signer struct{ private ed25519.PrivateKey }

// New makes a key.
func New() Signer {
	_, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		panic(err)
	}
	return Signer{private}
}

// PublicKey returns the line of a .pub file, without its line end.
func (s Signer) PublicKey() string {
	return keyType + " " + base64.StdEncoding.EncodeToString(s.key()) + " only for a test"
}

func (s Signer) key() []byte {
	return Fields([]byte(keyType), s.private.Public().(ed25519.PublicKey))
}

// Sign returns what ssh-keygen -Y sign writes.
func (s Signer) Sign(namespace, text string) []byte {
	return Armor(s.Blob(namespace, "", "sha512", text))
}

// Blob returns the content of a signature. With a reserved field or another hash than sha256 and sha512
// it is one that nobody should accept, but the signature in it is right.
func (s Signer) Blob(namespace, reserved, hash, text string) []byte {
	long := sha512.Sum512([]byte(text))
	digest := long[:]
	if hash == "sha256" {
		short := sha256.Sum256([]byte(text))
		digest = short[:]
	}
	signed := Fields([]byte(namespace), []byte(reserved), []byte(hash), digest)
	signature := ed25519.Sign(s.private, append([]byte("SSHSIG"), signed...))
	return append([]byte("SSHSIG\x00\x00\x00\x01"), Fields(s.key(), []byte(namespace), []byte(reserved), []byte(hash),
		Fields([]byte(keyType), signature))...)
}

// Fields puts its length before each field.
func Fields(fields ...[]byte) []byte {
	var b []byte
	for _, f := range fields {
		b = binary.BigEndian.AppendUint32(b, uint32(len(f)))
		b = append(b, f...)
	}
	return b
}

// Armor writes a blob as ssh-keygen does.
func Armor(blob []byte) []byte {
	b := []byte("-----BEGIN SSH SIGNATURE-----\n")
	for text := base64.StdEncoding.EncodeToString(blob); text != ""; {
		n := min(70, len(text))
		b = append(append(b, text[:n]...), '\n')
		text = text[n:]
	}
	return append(b, "-----END SSH SIGNATURE-----\n"...)
}
