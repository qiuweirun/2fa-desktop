package core

import (
	"bytes"
	"os"
	"time"
)

// writeFile writes a file, used by the tests.
func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o600)
}

// readFile reads a file, used by the tests.
func readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

// contains reports whether the haystack holds the needle.
func contains(haystack []byte, needle string) bool {
	return bytes.Contains(haystack, []byte(needle))
}

// nowFn returns the current time, used by the smoke tests.
func nowFn() time.Time { return time.Now() }
