package main

import "testing"

func mirrorPieces(b Board) Board {
	var mirrored Board
	for square, p := range b.squares {
		if p != None {
			mirrored.squares[square^56] = p.pType() | opposite(p.pColor())
		}
	}
	return mirrored
}

func TestEvaluationSymmetry(t *testing.T) {
	for _, fen := range []string{
		startFEN,
		"r3k2r/pp3ppp/2n1bn2/2qp4/3P4/2N1PN2/PPQ1BPPP/R3K2R w KQkq - 0 1",
		"6k1/5p1p/6p1/7N/2B5/8/5PPP/3Q2K1 w - - 0 1",
	} {
		b, err := boardFromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		original := b
		if evaluate(b) != -evaluate(mirrorPieces(b)) {
			t.Fatal("swapping colors and flipping ranks must negate evaluation")
		}
		if b != original {
			t.Fatal("evaluation changed board")
		}
	}
	b, _ := boardFromFEN(startFEN)
	if evaluate(b) != 0 {
		t.Fatal("starting position should be balanced")
	}
}

func TestPiecePlacement(t *testing.T) {
	for _, tc := range []struct {
		piece         Piece
		worse, better string
	}{
		{Knight, "a1", "d4"},
		{Bishop, "a1", "d4"},
		{Pawn, "e2", "e4"},
		{Rook, "a1", "a7"},
		{Queen, "a1", "d4"},
		{King, "a1", "d4"},
	} {
		worse, _ := coordinateToIndex(tc.worse)
		better, _ := coordinateToIndex(tc.better)
		var before, after Board
		before.squares[worse], after.squares[better] = White|tc.piece, White|tc.piece
		if evaluate(after) <= evaluate(before) {
			t.Errorf("white %d should prefer %s to %s", tc.piece, tc.better, tc.worse)
		}
		before, after = Board{}, Board{}
		before.squares[worse^56], after.squares[better^56] = Black|tc.piece, Black|tc.piece
		if evaluate(after) >= evaluate(before) {
			t.Errorf("black %d improvement must lower White's score", tc.piece)
		}
	}
}

func TestKingPhaseBlend(t *testing.T) {
	for _, queens := range []int{0, 3, 6, 7} {
		var before Board
		before.squares[60], before.squares[4] = White|King, Black|King
		// Keep both king squares off the queens' rays to isolate the phase blend.
		queenSquares := []int{8, 10, 14, 15, 16, 17, 22}
		for _, square := range queenSquares[:queens] {
			before.squares[square] = White | Queen
		}
		after := before
		after.squares[60], after.squares[27] = None, White|King
		phase := min(queens*4, 24)
		startBonus := (pieceSquareTables[King][60]*phase + endgameKingTable[60]*(24-phase)) / 24
		endBonus := (pieceSquareTables[King][27]*phase + endgameKingTable[27]*(24-phase)) / 24
		if got := evaluate(after) - evaluate(before); got != endBonus-startBonus {
			t.Fatalf("phase %d: got %d want %d", phase, got, endBonus-startBonus)
		}
		if phase == 0 && evaluate(after) <= evaluate(before) {
			t.Fatal("endgame king should favor the center")
		}
		if phase == 24 && evaluate(after) >= evaluate(before) {
			t.Fatal("opening king should favor shelter")
		}
		if evaluate(mirrorPieces(before)) != -evaluate(before) || evaluate(mirrorPieces(after)) != -evaluate(after) {
			t.Fatal("king blend is not symmetric")
		}
	}
}

func TestBishopPairBonus(t *testing.T) {
	for _, color := range []Piece{White, Black} {
		var b Board
		sign := 1
		if color == Black {
			sign = -1
		}
		withoutPair := 0
		for i, square := range []int{58, 61, 42} {
			target := square
			if color == Black {
				target ^= 56
			}
			b.squares[target] = color | Bishop
			// These bishops have 7, 7 and 11 unobstructed destinations.
			mobility := [...]int{7, 7, 11}
			withoutPair += 330 + pieceSquareTables[Bishop][square] + (mobility[i]-mobilityBase[Bishop])*mobilityWeight[Bishop]
			want := withoutPair
			if i >= 1 {
				want += 30
			}
			if got := evaluate(b); got != sign*want {
				t.Fatalf("%d bishops of color %d: got %d want %d", i+1, color, got, sign*want)
			}
		}
	}
	var b Board
	b.squares[58], b.squares[61] = White|Bishop, White|Bishop
	b.squares[2], b.squares[5] = Black|Bishop, Black|Bishop
	if evaluate(b) != 0 {
		t.Fatal("equal bishop pairs should balance")
	}
}

func TestKnightMobility(t *testing.T) {
	// d4 and e4 have identical placement bonuses. Only the d4 knight can
	// reach b3, which is either occupied by White or controlled by Black.
	for _, fen := range []string{
		"7k/8/8/8/3N4/1P6/8/7K w - - 0 1",
		"7k/8/8/8/p2N4/8/8/7K w - - 0 1",
	} {
		b := position(t, fen)
		restricted := evaluate(b)
		b.squares[35], b.squares[36] = None, White|Knight
		if delta := evaluate(b) - restricted; delta != mobilityWeight[Knight] {
			t.Errorf("%s: one extra knight destination worth %d, want %d", fen, delta, mobilityWeight[Knight])
		}
	}
}

func TestKingShelter(t *testing.T) {
	for _, side := range []int{0, 1} {
		var pawns [2][8]uint8
		king, near, far := 63, 6, 5 // h1, second and third ranks
		if side == 1 {
			king, near, far = 7, 1, 2
		}
		open := kingShelter(pawns, king, side)
		pawns[1-side][6] = 1 << far
		semiOpen := kingShelter(pawns, king, side)
		pawns[side][6] = 1 << far
		pawns[1-side][6] = 0
		advanced := kingShelter(pawns, king, side)
		pawns[side][6] = 1 << near
		intact := kingShelter(pawns, king, side)
		if !(open < semiOpen && semiOpen < advanced && advanced < intact) {
			t.Fatalf("side %d shelter scores: open %d, semi-open %d, advanced %d, intact %d", side, open, semiOpen, advanced, intact)
		}
		pawns[side][0] = 1 << near
		if kingShelter(pawns, king, side) != intact {
			t.Fatal("shelter wrapped from the h-file to the a-file")
		}
	}
}

func TestKingSafetyTapers(t *testing.T) {
	// Both king squares have the same placement bonus in each game phase.
	b := position(t, "4k3/4q3/8/8/8/8/5PPP/1K6 w - - 0 1")
	sheltered := b
	sheltered.squares[57], sheltered.squares[62] = None, White|King
	if evaluate(sheltered) <= evaluate(b) {
		t.Fatal("king should prefer the pawn shield while a queen remains")
	}
	b.squares[12], sheltered.squares[12] = None, None
	if evaluate(sheltered) != evaluate(b) {
		t.Fatal("shelter should have no effect in a pawn endgame")
	}
}

func TestKingZonePressure(t *testing.T) {
	// The rook on a1 controls a7 and a8 beside the b8 king. Moving the
	// king to g8 changes neither the rook's mobility nor king placement.
	b := position(t, "1k6/8/8/8/8/8/8/R6K b - - 0 1")
	pressure := evaluate(b)
	b.squares[1], b.squares[6] = None, Black|King
	if pressure <= evaluate(b) {
		t.Fatal("white should benefit from rook attacks beside the black king")
	}

	// Only the d6 pawn controls c7, next to the black king.
	b = position(t, "1k6/8/3P4/8/8/7R/8/6KQ b - - 0 1")
	pressure = evaluate(b)
	b.squares[19], b.squares[20] = None, White|Pawn
	if pressure <= evaluate(b) {
		t.Fatal("white should benefit from pawn attacks beside the black king")
	}
}

func TestRookFileBonuses(t *testing.T) {
	// Knights block the d- and e-files equally, keeping rook mobility fixed.
	for _, tc := range []struct {
		pawn Piece
		want int
	}{
		{None, 0},
		{Black | Pawn, 10},
		{White | Pawn, 20},
	} {
		before := position(t, "7k/8/8/8/3R4/3NN3/8/7K w - - 0 1")
		before.squares[51] = tc.pawn // d2
		after := before
		after.squares[35], after.squares[36] = None, White|Rook // d4 to e4
		if delta := evaluate(after) - evaluate(before); delta != tc.want {
			t.Errorf("pawn %d: white gained %d, want %d", tc.pawn, delta, tc.want)
		}
		if delta := evaluate(mirrorPieces(before)) - evaluate(mirrorPieces(after)); delta != tc.want {
			t.Errorf("pawn %d: black gained %d, want %d", tc.pawn, delta, tc.want)
		}
	}
}

func TestConnectedPassedPawns(t *testing.T) {
	for _, tc := range []struct {
		files [8]uint8
		want  int
	}{
		{[8]uint8{1, 1}, 10},
		{[8]uint8{3, 4}, 20},
		{[8]uint8{4, 3}, 20},
		{[8]uint8{6: 6, 7: 6}, 45},
		{[8]uint8{3, 3, 3}, 40},
		{[8]uint8{3, 1}, 0},
		{[8]uint8{3, 0, 3}, 0},
		{[8]uint8{0: 3, 7: 3}, 0},
	} {
		if got := connectedPassedPawnBonus(tc.files); got != tc.want {
			t.Errorf("passers %v: got %d want %d", tc.files, got, tc.want)
		}
	}
}

func TestConnectedPassedPawnEvaluation(t *testing.T) {
	// White d4 and e5 are linked. A black pawn on c6 stops d4 from
	// passing, so e5 keeps its individual bonus but loses the pair bonus.
	b := position(t, "7k/8/8/4P3/3P4/8/8/7K w - - 0 1")
	d4 := 100 + pieceSquareTables[Pawn][35]
	e5 := 100 + pieceSquareTables[Pawn][28]
	want := d4 + e5 + 20 + 35 + 20 // two passed bonuses plus one pair
	if evaluate(b) != want || evaluate(mirrorPieces(b)) != -want {
		t.Fatal("connected passers should gain one pair bonus for either color")
	}

	b.squares[18] = Black | Pawn // c6
	c6 := 100 + pieceSquareTables[Pawn][18^56] - isolatedPawnPenalty
	want = d4 + e5 + 35 - c6
	if evaluate(b) != want || evaluate(mirrorPieces(b)) != -want {
		t.Fatal("a passed pawn beside a non-passer should not earn a pair bonus")
	}
}

func TestPawnPenalties(t *testing.T) {
	for _, tc := range []struct {
		name    string
		squares []string
		penalty int
	}{
		{"no pawns", nil, 0},
		{"isolated", []string{"d4"}, 15},
		{"connected", []string{"d4", "e2"}, 0},
		{"doubled isolated", []string{"d4", "d3"}, 40},
		{"tripled isolated", []string{"d4", "d3", "d2"}, 65},
		{"doubled supported", []string{"d4", "d3", "e2"}, 10},
		{"tripled supported", []string{"d4", "d3", "d2", "e2"}, 20},
		{"edge isolated", []string{"a4"}, 15},
		{"edge supported", []string{"a4", "b2"}, 0},
		{"edges do not connect", []string{"a4", "h4"}, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, color := range []Piece{White, Black} {
				var b Board
				raw := 0
				for _, s := range tc.squares {
					square, err := coordinateToIndex(s)
					if err != nil {
						t.Fatal(err)
					}
					passed := [8]int{0, 100, 60, 35, 20, 10, 5, 0}
					raw += 100 + pieceSquareTables[Pawn][square] + passed[square/8]
					if color == Black {
						square ^= 56
					}
					b.squares[square] = color | Pawn
				}
				original := b
				want := raw - tc.penalty
				if color == Black {
					want = -want
				}
				if got := evaluate(b); got != want {
					t.Fatalf("color %d: got %d want %d", color, got, want)
				}
				if b != original {
					t.Fatal("evaluation changed board")
				}
			}
		})
	}
	var b Board
	raw := 0
	for _, tc := range []struct {
		square string
		color  Piece
	}{{"d4", White}, {"e5", Black}, {"f5", Black}} {
		square, _ := coordinateToIndex(tc.square)
		b.squares[square] = tc.color | Pawn
		if tc.color == White {
			raw += 100 + pieceSquareTables[Pawn][square]
		} else {
			raw -= 100 + pieceSquareTables[Pawn][square^56]
			if tc.square == "f5" {
				raw -= 20
			}
		}
	}
	if got := evaluate(b); got != raw-15 {
		t.Fatal("enemy pawns should not prevent isolation")
	}
	start, _ := boardFromFEN(startFEN)
	if evaluate(start) != 0 {
		t.Fatal("starting position should remain balanced")
	}
}

func TestPassedPawnBonuses(t *testing.T) {
	for _, tc := range []struct {
		square  string
		enemies []string
		want    int
	}{
		{"e2", nil, 5},
		{"e3", nil, 10},
		{"e4", nil, 20},
		{"e5", nil, 35},
		{"e6", nil, 60},
		{"e7", nil, 100},
		{"e4", []string{"e6"}, 0},
		{"e4", []string{"d6"}, 0},
		{"e4", []string{"f5"}, 0},
		{"e4", []string{"g6"}, 20},
		{"e4", []string{"e3"}, 20},
		{"e4", []string{"d4"}, 20},
		{"a4", []string{"b5"}, 0},
		{"h4", []string{"g5"}, 0},
		{"a4", []string{"h5"}, 20},
		{"h4", []string{"a5"}, 20},
	} {
		for _, color := range []Piece{White, Black} {
			square, err := coordinateToIndex(tc.square)
			if err != nil {
				t.Fatal(err)
			}
			side := 0
			if color == Black {
				side = 1
				square ^= 56
			}
			var ranks [2][8]uint8
			ranks[side][square%8] |= 1 << (square / 8)
			for _, s := range tc.enemies {
				enemySquare, err := coordinateToIndex(s)
				if err != nil {
					t.Fatal(err)
				}
				if color == Black {
					enemySquare ^= 56
				}
				ranks[1-side][enemySquare%8] |= 1 << (enemySquare / 8)
			}
			if got := passedPawnBonus(ranks, square, color); got != tc.want {
				t.Fatalf("%s vs %v color %d got %d want %d", tc.square, tc.enemies, color, got, tc.want)
			}
		}
	}
}

func TestPassedPawnEvaluation(t *testing.T) {
	var white, black Board
	square, _ := coordinateToIndex("e4")
	white.squares[square] = White | Pawn
	black.squares[square^56] = Black | Pawn
	want := 100 + pieceSquareTables[Pawn][square] + 20 - isolatedPawnPenalty
	if evaluate(white) != want || evaluate(black) != -want {
		t.Fatal("passed pawn bonus missing from evaluation")
	}
	b, err := boardFromFEN("7k/8/8/8/4P3/8/8/7K w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	original := b
	evaluate(b)
	if b != original {
		t.Fatal("evaluation changed board")
	}
}
