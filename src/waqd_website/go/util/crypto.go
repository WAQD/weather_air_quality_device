// Package util contains small helpers shared across packages.
package util

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

// SHA256Hex returns the hex-encoded SHA-256 digest of value.
func SHA256Hex(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

// RandomToken returns a random hex string of the given character length.
// Panics if the system entropy source fails (unrecoverable).
func RandomToken(length int) string {
	bytes := make([]byte, (length+1)/2)
	_, err := rand.Read(bytes)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(bytes)[:length]
}

// RandomHexKey returns a random hex string of 2*byteLength characters.
// Panics if the system entropy source fails (unrecoverable).
func RandomHexKey(byteLength int) string {
	bytes := make([]byte, byteLength)
	_, err := rand.Read(bytes)
	if err != nil {
		panic(err)
	}
	return hex.EncodeToString(bytes)
}
