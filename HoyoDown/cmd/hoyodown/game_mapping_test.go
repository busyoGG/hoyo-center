package main

import "testing"

func TestHygCNMapping(t *testing.T) {
	if got := resolveGameID("CNREL", "hyg"); got != "ERYDdvf0w8" {
		t.Fatalf("incorrect hyg CN mapping: %q", got)
	}
	if got := resolveGameID("CNREL", "HYG"); got != resolveGameID("CNREL", "hyg") {
		t.Fatal("code lookup should be case insensitive")
	}
}
