package main

import "testing"

func TestPerft(t *testing.T) {
	for _, tc := range []struct {
		name, fen   string
		depth, want int
	}{
		{"start-depth-zero", startFEN, 0, 1},
		{"start-depth-one", startFEN, 1, 20},
		{"start-depth-two", startFEN, 2, 400},
		{"start-depth-three", startFEN, 3, 8902},
		{"start", startFEN, 4, 197281},
		{"stalemate", "7k/5K2/6Q1/8/8/8/8/8 b - - 0 1", 1, 0},
		{"ignore-draws", "7k/8/8/8/8/8/8/7K w - - 150 1", 1, 3},
		{"kiwipete", "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", 3, 97862},
		{"rook-pawn-endgame", "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", 4, 43238},
		{"promotion-castling", "r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", 3, 9467},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := position(t, tc.fen)
			original := b
			if got := Perft(b, tc.depth); got != uint64(tc.want) {
				t.Fatalf("got %d nodes, want %d", got, tc.want)
			}
			if b != original {
				t.Fatal("Perft changed the board")
			}
		})
	}
}

func TestBufferedPerft(t *testing.T) {
	b, _ := boardFromFEN(startFEN)
	buffers := new(moveBuffers)
	var count func(Board, int, int) uint64
	count = func(b Board, depth, ply int) uint64 {
		if depth == 0 {
			return 1
		}
		var nodes uint64
		for _, m := range buffers.generate(b, ply, false) {
			next := b
			next.makeMove(m)
			nodes += count(next, depth-1, ply+1)
		}
		return nodes
	}
	if got := count(b, 4, 0); got != 197281 {
		t.Fatalf("buffered perft got %d want 197281", got)
	}
}
