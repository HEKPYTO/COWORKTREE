package main

import "testing"

func TestFixtureConfigErrorAllowsZeroBytes(t *testing.T) {
	cfg := FixtureConfig{
		Tracked:      3,
		Payload:      3,
		TrackedBytes: 0,
		PayloadBytes: 0,
		SparseBytes:  0,
		Adds:         1,
	}
	if got := fixtureConfigError(cfg); got != "" {
		t.Fatalf("zero-byte config error = %q, want none", got)
	}
}

func TestFixtureConfigErrorRejectsNegativeBytes(t *testing.T) {
	cfg := DefaultFixtureConfig()
	cfg.TrackedBytes = -1
	if got := fixtureConfigError(cfg); got != "-tracked-bytes must be >= 0" {
		t.Fatalf("negative tracked bytes error = %q", got)
	}
	cfg = DefaultFixtureConfig()
	cfg.PayloadBytes = -1
	if got := fixtureConfigError(cfg); got != "-payload-bytes must be >= 0" {
		t.Fatalf("negative payload bytes error = %q", got)
	}
}
