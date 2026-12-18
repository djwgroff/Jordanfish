package main

import "testing"

func TestUndoCapture(t *testing.T) {
	b := position(t, "7k/8/8/8/8/p7/R7/7K w - - 7 8")
	m, err := findMove("a2a3", GenerateLegalMoves(b))
	if err != nil {
		t.Fatal(err)
	}
	original := b
	previous := b.makeMove(m)
	b.unMakeMove(previous)
	if b != original {
		t.Fatal("capture undo lost state")
	}
}

func TestParseErrors(t *testing.T) {
	for _, s := range []string{"", "e2", "e2e", "i2a3", "a0a1", "a9a8", "e2e4x", "e2e4qq", "é2e4"} {
		if _, err := parseMove(s); err == nil {
			t.Errorf("accepted bad move %q", s)
		}
	}
	for _, s := range []string{"", "8", "9/8/8/8/8/8/8/8", "8/8/8/8/8/8/8/8", "7k/8/8/8/8/8/8/7X", "7k/8/8/8/8/8/8/6KP", "7k/8/8/8/8/8/8/7K x - - 0 1", "7k/8/8/8/8/8/8/7K w K - 0 1", "7k/8/8/8/8/8/8/7K w - e4 0 1", "7k/8/8/8/8/8/8/7K w - - -1 1", "7k/8/8/8/8/8/8/7K w - - 0 0"} {
		if _, err := boardFromFEN(s); err == nil {
			t.Errorf("accepted bad FEN %q", s)
		}
	}
	b := position(t, "7k/8/8/8/8/8/8/7K b - - 42 17")
	if b.colorToMove != Black || b.halfmove != 42 || b.fullmove != 17 {
		t.Fatal("FEN counters not loaded")
	}
}

func TestGameEndings(t *testing.T) {
	b := position(t, startFEN)
	for _, s := range []string{"f2f3", "e7e5", "g2g4", "d8h4"} {
		move(t, &b, s)
	}
	if got := gameResult(b, GenerateLegalMoves(b), 1); got != "Checkmate. Black wins." {
		t.Fatal(got)
	}
	b = position(t, "7k/5K2/6Q1/8/8/8/8/8 b - - 0 1")
	if got := gameResult(b, GenerateLegalMoves(b), 1); got != "Draw by stalemate." {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		fen  string
		want bool
	}{
		{"7k/8/8/8/8/8/8/7K", true},
		{"7k/8/8/8/8/8/8/5B1K", true},
		{"7k/8/8/8/8/8/8/5N1K", true},
		{"7k/8/8/8/8/8/5b2/6BK", true}, // same color bishops
		{"7k/8/8/8/8/8/6b1/6BK", false},
		{"7k/8/8/8/8/8/8/4NN1K", false},
		{"7k/8/8/8/8/8/8/4BN1K", false},
	} {
		if got := position(t, tc.fen).insufficientMaterial(); got != tc.want {
			t.Errorf("material: %s got %v", tc.fen, got)
		}
	}
	b = position(t, startFEN)
	b.halfmove = 100
	if drawClaim(b, 1) == "" || gameResult(b, GenerateLegalMoves(b), 1) != "" {
		t.Fatal("50 moves should be claimable only")
	}
	b.halfmove = 150
	if gameResult(b, GenerateLegalMoves(b), 1) != "Draw by the seventy-five-move rule." {
		t.Fatal("75-move draw missing")
	}
	b.halfmove = 0
	if drawClaim(b, 3) == "" || gameResult(b, GenerateLegalMoves(b), 5) != "Draw by fivefold repetition." {
		t.Fatal("repetition draw missing")
	}
}

func TestRepetitionKey(t *testing.T) {
	b := position(t, startFEN)
	key := b.key()
	for _, s := range []string{"g1f3", "g8f6", "f3g1", "f6g8"} {
		move(t, &b, s)
	}
	if b.key() != key {
		t.Fatal("move counters prevent repetition")
	}
	noEP := position(t, "7k/8/8/3p4/8/8/8/7K w - - 0 1")
	withEP := position(t, "7k/8/8/3p4/8/8/8/7K w - d6 0 1")
	if noEP.key() != withEP.key() {
		t.Fatal("unusable EP target changes repetition")
	}
	withEP = position(t, "7k/8/8/3pP3/8/8/8/7K w - d6 0 1")
	noEP = withEP
	noEP.enPassant = -1
	if noEP.key() == withEP.key() {
		t.Fatal("legal EP capture ignored in repetition")
	}
	withEP = position(t, "7k/8/8/r4pPK/8/8/8/8 w - f6 0 1")
	noEP = withEP
	noEP.enPassant = -1
	if noEP.key() != withEP.key() {
		t.Fatal("pinned EP capture changes repetition")
	}
}
