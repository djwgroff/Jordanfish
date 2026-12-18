package main

import "testing"

func position(t *testing.T, fen string) Board {
	t.Helper()
	b, err := boardFromFEN(fen)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func move(t *testing.T, b *Board, s string) {
	t.Helper()
	m, err := findMove(s, GenerateLegalMoves(*b))
	if err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	b.makeMove(m)
}

func hasMove(b Board, s string) bool { _, err := findMove(s, GenerateLegalMoves(b)); return err == nil }
