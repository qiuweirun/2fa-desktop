package core

import (
	"runtime"
	"testing"
)

// TestUnlockReleasesTheDerivationMemory checks that the memory of the key
// derivation goes back to the operating system.
//
// Argon2id needs 64 MiB to be expensive to attack. The Go runtime keeps
// that memory for later use instead of returning it, so the process would
// sit on 64 MiB more than it needs for the rest of its life. In the task
// manager that shows up as a much heavier application.
func TestUnlockReleasesTheDerivationMemory(t *testing.T) {
	vault, _, _ := newTestVault(t)

	// A collection first, so the measurement starts from a clean heap
	// and only holds what the unlock itself leaves behind.
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}

	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	// The derivation buffer is 64 MiB. Half of that is far below it and
	// far above what an unlocked vault needs.
	const limit = 32 << 20
	if after.HeapAlloc > limit {
		t.Fatalf("the heap holds %d MiB after the unlock, want at most %d MiB",
			after.HeapAlloc>>20, limit>>20)
	}
	if after.HeapAlloc < before.HeapAlloc {
		t.Fatalf("the heap shrank from %d to %d, which cannot be right",
			before.HeapAlloc, after.HeapAlloc)
	}
}
