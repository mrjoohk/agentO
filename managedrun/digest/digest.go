// Package digest computes content digests over canonical JSON.
//
// Every digest the managed run compares (plan, approval target, final
// package, repair brief, failure signature) is the SHA-256 of the RFC 8785
// JSON Canonicalization Scheme (JCS) form of a value, written as
// "sha256:<64 lowercase hex>". Using one canonical form means a client and
// the daemon that compute a digest from the same meaning get the same bytes,
// regardless of key order, whitespace or number spelling.
package digest

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Prefix is the algorithm prefix of every Digest.
const Prefix = "sha256:"

// Digest is a "sha256:<hex>" content digest.
type Digest string

// OfBytes returns the digest of raw bytes.
func OfBytes(b []byte) Digest {
	sum := sha256.Sum256(b)
	return Digest(Prefix + hex.EncodeToString(sum[:]))
}

// Of returns the digest of the JCS canonical form of v.
func Of(v any) (Digest, error) {
	c, err := Canonicalize(v)
	if err != nil {
		return "", err
	}
	return OfBytes(c), nil
}

// MustOf is Of for values that are known to serialize (plain structs, maps of
// strings). It panics on error and is meant for internal call sites where an
// error would be a programming mistake.
func MustOf(v any) Digest {
	d, err := Of(v)
	if err != nil {
		panic("digest: " + err.Error())
	}
	return d
}

// Valid reports whether d has the "sha256:" prefix and 64 lowercase hex digits.
func (d Digest) Valid() bool {
	s := string(d)
	if !strings.HasPrefix(s, Prefix) {
		return false
	}
	h := s[len(Prefix):]
	if len(h) != 64 {
		return false
	}
	for i := 0; i < len(h); i++ {
		c := h[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// String returns the digest text.
func (d Digest) String() string { return string(d) }

// Short returns the first 12 hex digits, for logs and display.
func (d Digest) Short() string {
	s := strings.TrimPrefix(string(d), Prefix)
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
