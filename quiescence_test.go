package main

import "testing"

func referenceQuiescence(b Board, ply, extraPly int) int {
	moves := GenerateLegalMoves(b)
	if score, done := terminalScore(b, moves, ply); done {
		return score
	}
	best := evaluate(b)
	if extraPly >= maxQuiescencePly {
		return best
	}
	inCheck := kingAttacked(b, b.colorToMove)
	if inCheck {
		best = infinity
		if b.colorToMove == White {
			best = -infinity
		}
	}
	for _, m := range moves {
		if !inCheck && b.squares[m.to] == None && !m.isEnPassant && m.promotion == None {
			continue
		}
		next := b
		next.makeMove(m)
		score := referenceQuiescence(next, ply+1, extraPly+1)
		if b.colorToMove == White {
			best = max(best, score)
		} else {
			best = min(best, score)
		}
	}
	return best
}

func TestQuiescence(t *testing.T) {
	for _, fen := range []string{
		startFEN,
		"7k/8/8/3q4/8/8/8/K2R4 w - - 0 1",
		"k2r4/8/8/8/3Q4/8/8/7K b - - 0 1",
		"7k/8/8/3pP3/8/8/8/7K w - d6 0 1",
		"7k/P7/8/8/8/8/8/7K w - - 0 1",
		"1k4r1/8/8/8/8/8/8/R5K1 w - - 0 1",
	} {
		b, err := boardFromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		original := b
		want := referenceQuiescence(b, 0, 0)
		got := quiescence(b, -infinity, infinity, 0, 0)
		if got != want {
			t.Fatalf("%s: got %d want %d", fen, got, want)
		}
		if b != original {
			t.Fatal("quiescence changed board")
		}
	}
}

func TestQuiescenceTactics(t *testing.T) {
	for _, tc := range []struct {
		fen   string
		color Piece
	}{
		{"7k/8/8/3q4/8/8/8/K2R4 w - - 0 1", White},
		{"k2r4/8/8/8/3Q4/8/8/7K b - - 0 1", Black},
		{"7k/8/8/3pP3/8/8/8/7K w - d6 0 1", White},
		{"7k/P7/8/8/8/8/8/7K w - - 0 1", White},
	} {
		b, err := boardFromFEN(tc.fen)
		if err != nil {
			t.Fatal(err)
		}
		static := evaluate(b)
		got := quiescence(b, -infinity, infinity, 0, 0)
		if tc.color == White && got <= static || tc.color == Black && got >= static {
			t.Fatalf("missed tactical gain: %s", tc.fen)
		}
	}
}

func TestStandPatCutoff(t *testing.T) {
	for _, fen := range []string{
		"7k/8/8/3q4/8/8/8/K2R4 w - - 0 1",
		"k2r4/8/8/8/3Q4/8/8/7K b - - 0 1",
	} {
		b := position(t, fen)
		static := evaluate(b)
		alpha, beta := static-1, static
		if b.colorToMove == Black {
			alpha, beta = static, static+1
		}
		var buffers moveBuffers
		got := quiescenceBuffered(b, alpha, beta, 0, 0, nil, &buffers)
		if got != static || len(buffers.plies) != 0 {
			t.Fatalf("expected cutoff at %d before building tactical moves, got %d with %d buffers", static, got, len(buffers.plies))
		}
	}
}

func TestQuiescenceCheckEvasions(t *testing.T) {
	b, err := boardFromFEN("1k4r1/8/8/8/8/8/5P1P/R4RK1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range GenerateLegalMoves(b) {
		if b.squares[m.to] != None || m.isEnPassant || m.promotion != None {
			t.Fatal("test needs quiet evasions only")
		}
	}
	next := b
	move, err := findMove("g1h1", GenerateLegalMoves(b))
	if err != nil {
		t.Fatal(err)
	}
	next.makeMove(move)
	want := evaluate(next)
	if want >= evaluate(b) {
		t.Fatal("test needs a forced positional loss")
	}
	for _, window := range [][2]int{{-infinity, infinity}, {-infinity, -5}} {
		if got := quiescence(b, window[0], window[1], 0, 0); got != want {
			t.Fatalf("check evasion got %d want %d", got, want)
		}
	}
}

func TestQuiescenceTerminalAndLimit(t *testing.T) {
	for _, tc := range []struct {
		fen  string
		want int
	}{
		{"7k/6Q1/5K2/8/8/8/8/8 b - - 0 1", mateScore - 7},
		{"7k/5K2/6Q1/8/8/8/8/8 b - - 0 1", 0},
		{"7k/8/8/8/8/8/8/R6K w - - 150 1", 0},
		{"7k/8/8/8/8/8/8/7K w - - 0 1", 0},
	} {
		b, err := boardFromFEN(tc.fen)
		if err != nil {
			t.Fatal(err)
		}
		for _, extra := range []int{0, maxQuiescencePly} {
			if got := quiescence(b, -infinity, infinity, 7, extra); got != tc.want {
				t.Fatalf("got %d want %d", got, tc.want)
			}
		}
	}
	b, _ := boardFromFEN("7k/8/8/3q4/8/8/8/K2R4 w - - 0 1")
	if quiescence(b, -infinity, infinity, 0, maxQuiescencePly) != evaluate(b) {
		t.Fatal("extension cap not respected")
	}
}
