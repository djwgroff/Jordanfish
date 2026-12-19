package main

import "testing"

func TestKingSafety(t *testing.T) {
	b := position(t, "k3r3/8/8/8/8/8/4R3/4K3 w - - 0 1")
	if hasMove(b, "e2f2") {
		t.Fatal("pinned rook allowed to expose king")
	}
	b = position(t, "7k/8/8/3p4/8/4K3/8/8 w - - 0 1")
	if hasMove(b, "e3e4") {
		t.Fatal("king can move onto pawn attack")
	}
	b = position(t, "8/8/8/4k3/8/4K3/8/8 w - - 0 1")
	if hasMove(b, "e3e4") {
		t.Fatal("kings can become adjacent")
	}
}

func TestPawnRules(t *testing.T) {
	b := position(t, startFEN)
	move(t, &b, "e2e4")
	if b.enPassant != 44 || b.halfmove != 0 {
		t.Fatal("double push state incorrect")
	}
	b = position(t, "7k/8/8/8/8/4n3/4P3/7K w - - 0 1")
	if hasMove(b, "e2e4") || hasMove(b, "e2e3") {
		t.Fatal("pawn jumps blocker")
	}
	for _, color := range []string{"w", "b"} {
		fen, from, to, pc := "7k/P7/8/8/8/8/8/7K w - - 0 1", "a7", "a8", White
		if color == "b" {
			fen, from, to, pc = "7k/8/8/8/8/8/p7/7K b - - 0 1", "a2", "a1", Black
		}
		for suffix, typ := range map[string]Piece{"q": Queen, "r": Rook, "b": Bishop, "n": Knight} {
			b = position(t, fen)
			move(t, &b, from+to+suffix)
			sq, _ := coordinateToIndex(to)
			if b.squares[sq] != pc|typ {
				t.Fatal("wrong promotion")
			}
			GenerateLegalMoves(b)
		}
	}
}

func TestEnPassant(t *testing.T) {
	b := position(t, "7k/8/8/3pP3/8/8/8/7K w - d6 0 2")
	previous := b
	move(t, &b, "e5d6")
	if b.squares[27] != None || b.squares[19] != White|Pawn || b.enPassant != -1 {
		t.Fatal("en passant not applied")
	}
	b.unMakeMove(previous)
	if b != previous {
		t.Fatal("undo did not restore en passant state")
	}
	move(t, &b, "h1g1")
	if b.enPassant != -1 {
		t.Fatal("en passant did not expire")
	}
	b = position(t, "7k/8/8/r4pPK/8/8/8/8 w - f6 0 2")
	if hasMove(b, "g5f6") {
		t.Fatal("en passant exposes rook check")
	}
}

func TestCastling(t *testing.T) {
	for _, tc := range []struct {
		fen, move  string
		king, rook int
		color      Piece
	}{
		{"r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "e1g1", 62, 61, White},
		{"r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "e1c1", 58, 59, White},
		{"r3k2r/8/8/8/8/8/8/R3K2R b KQkq - 0 1", "e8g8", 6, 5, Black},
		{"r3k2r/8/8/8/8/8/8/R3K2R b KQkq - 0 1", "e8c8", 2, 3, Black},
	} {
		b := position(t, tc.fen)
		previous := b
		move(t, &b, tc.move)
		if b.squares[tc.king] != tc.color|King || b.squares[tc.rook] != tc.color|Rook {
			t.Fatal("castling pieces misplaced")
		}
		b.unMakeMove(previous)
		if b != previous {
			t.Fatal("castling undo failed")
		}
	}
	for _, fen := range []string{
		"4kr2/8/8/8/8/8/8/4K2R w K - 0 1",  // through check
		"4k1r1/8/8/8/8/8/8/4K2R w K - 0 1", // into check
		"k3r3/8/8/8/8/8/8/4K2R w K - 0 1",  // out of check
		"4k3/8/8/8/8/8/8/4KB1R w K - 0 1",  // blocked
		"4k3/8/8/8/8/8/8/4K2R w - - 0 1",   // no right
	} {
		if hasMove(position(t, fen), "e1g1") {
			t.Fatalf("illegal castle: %s", fen)
		}
	}
	b := position(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	move(t, &b, "h1h8")
	if b.castling&(whiteKingSide|blackKingSide) != 0 {
		t.Fatal("rook move/capture kept castling rights")
	}
	b = position(t, "4k3/8/8/8/8/8/8/4K2R w K - 0 1")
	for _, s := range []string{"h1h2", "e8e7", "h2h1", "e7e8"} {
		move(t, &b, s)
	}
	if hasMove(b, "e1g1") {
		t.Fatal("rook returning home restored castling")
	}
}

func TestCastleVisitorStopsEarly(t *testing.T) {
	b := position(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	var castles []Move
	visitMoves(b, false, func(m Move) bool {
		if b.squares[m.from].pType() == King && abs(m.to-m.from) == 2 {
			castles = append(castles, m)
			return true
		}
		if len(castles) != 0 {
			t.Fatal("continued after the visitor requested a stop")
		}
		return false
	})
	if len(castles) != 1 || castles[0].String() != "e1g1" {
		t.Fatalf("expected only the first castle, got %v", castles)
	}
}

func TestPinnedPieces(t *testing.T) {
	for _, tc := range []struct {
		fen    string
		pinned []string
	}{
		{"k3r3/8/8/8/8/8/4R3/4K3 w - - 0 1", []string{"e2"}},
		{"k7/8/7b/8/8/8/3B4/2K5 w - - 0 1", []string{"d2"}},
		{"k7/8/7q/8/8/8/3N4/2K5 w - - 0 1", []string{"d2"}},
		{"k7/8/7r/8/8/8/3B4/2K5 w - - 0 1", nil},
		{"k3r3/8/8/8/8/4P3/4R3/4K3 w - - 0 1", nil},
		{"k3r3/8/8/8/8/4p3/4R3/4K3 w - - 0 1", nil},
		{"k3r3/8/8/8/8/8/4N3/4K3 w - - 0 1", []string{"e2"}},
		{"k2rr3/4P3/8/8/8/8/8/4K3 w - - 0 1", []string{"e7"}},
	} {
		b, err := boardFromFEN(tc.fen)
		if err != nil {
			t.Fatal(err)
		}
		for _, color := range []Piece{White, Black} {
			board := b
			var want [64]bool
			if color == Black {
				board = Board{colorToMove: Black, enPassant: -1}
				for square, p := range b.squares {
					if p != None {
						board.squares[square^56] = opposite(p.pColor()) | p.pType()
					}
				}
			}
			for _, s := range tc.pinned {
				square, _ := coordinateToIndex(s)
				if color == Black {
					square ^= 56
				}
				want[square] = true
			}
			if got := pinnedPieces(board, findKing(board, color)); got != want {
				t.Fatalf("incorrect pins for %s color %d", tc.fen, color)
			}
		}
	}
}

func TestPinnedMoveLegality(t *testing.T) {
	for _, tc := range []struct {
		fen            string
		legal, illegal []string
	}{
		{"k3r3/8/8/8/8/8/4R3/4K3 w - - 0 1", []string{"e2e3", "e2e8"}, []string{"e2d2"}},
		{"k7/8/7b/8/8/8/3B4/2K5 w - - 0 1", []string{"d2e3", "d2h6"}, []string{"d2c3"}},
		{"k3r3/8/8/8/8/3b4/4P3/4K3 w - - 0 1", []string{"e2e3", "e2e4"}, []string{"e2d3"}},
		{"k2rr3/4P3/8/8/8/8/8/4K3 w - - 0 1", nil, []string{"e7d8q", "e7d8n"}},
		{"7k/8/8/r4pPK/8/8/8/8 w - f6 0 1", []string{"g5g6"}, []string{"g5f6"}},
	} {
		b, err := boardFromFEN(tc.fen)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range tc.legal {
			if !hasMove(b, s) {
				t.Fatalf("rejected legal move %s from %s", s, tc.fen)
			}
		}
		for _, s := range tc.illegal {
			if hasMove(b, s) {
				t.Fatalf("accepted illegal move %s from %s", s, tc.fen)
			}
		}
	}
	b, err := boardFromFEN("k3r3/8/8/8/1b6/8/8/4K2R w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	king := findKing(b, White)
	moves := GenerateLegalMoves(b)
	if len(moves) == 0 {
		t.Fatal("test needs a legal escape")
	}
	for _, m := range moves {
		if m.from != king {
			t.Fatal("non king move escaped double check")
		}
	}
}
