package main

import "testing"

func TestTranspositionScores(t *testing.T) {
	for _, fen := range []string{
		startFEN,
		"7k/8/8/3q4/8/8/8/K2R4 w - - 0 1",
		"k2r4/8/8/8/3Q4/8/8/7K b - - 0 1",
		"7k/8/5KQ1/8/8/8/8/8 w - - 0 1",
	} {
		b, err := boardFromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		original := b
		want, _, wantOK := search(b, 3, -infinity, infinity, 0, nil)
		table := newTranspositionTable(3)
		search(b, 1, -infinity, infinity, 0, table)
		got, move, ok := search(b, 3, -infinity, infinity, 0, table)
		if got != want || ok != wantOK {
			t.Fatalf("cached search got %d want %d for %s", got, want, fen)
		}
		key := tableKey(b)
		if entry, exists := table.bucket(key).lookup(key); !exists || entry.depth != 3 || entry.bound != exactScore {
			t.Fatal("root result not cached")
		}
		again, cachedMove, _ := search(b, 3, -infinity, infinity, 0, table)
		if again != got || cachedMove != move {
			t.Fatal("cached result changed")
		}
		next := b
		next.makeMove(move)
		if referenceScore(next, 2, 1) != want {
			t.Fatal("cached move does not achieve best score")
		}
		if b != original {
			t.Fatal("search changed board")
		}
	}
}

func TestTranspositionBounds(t *testing.T) {
	b, err := boardFromFEN(startFEN)
	if err != nil {
		t.Fatal(err)
	}
	want, _, _ := search(b, 3, -infinity, infinity, 0, nil)
	for _, tc := range []struct {
		alpha, beta int
		bound       scoreBound
	}{
		{want - 2, want - 1, lowerBound},
		{want + 1, want + 2, upperBound},
	} {
		table := newTranspositionTable(3)
		score, _, _ := search(b, 3, tc.alpha, tc.beta, 0, table)
		key := tableKey(b)
		if entry, ok := table.bucket(key).lookup(key); !ok || entry.bound != tc.bound {
			t.Fatal("incorrect bound flag")
		}
		if tc.bound == lowerBound && score < tc.beta || tc.bound == upperBound && score > tc.alpha {
			t.Fatal("incorrect cutoff bound")
		}
		got, _, _ := search(b, 3, -infinity, infinity, 0, table)
		if got != want {
			t.Fatalf("bound reused as exact score: got %d want %d", got, want)
		}
	}
}

func TestTranspositionMateDistance(t *testing.T) {
	for _, fen := range []string{
		"7k/8/5KQ1/8/8/8/8/8 w - - 0 1",
		"8/8/8/8/8/5kq1/8/7K b - - 0 1",
	} {
		b, err := boardFromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		table := newTranspositionTable(2)
		score, _, _ := search(b, 2, -infinity, infinity, 0, table)
		want := mateScore - 1
		if b.colorToMove == Black {
			want = -want
		}
		if score != want {
			t.Fatal("missed mate in one")
		}
		cached, _, _ := search(b, 2, -infinity, infinity, 5, table)
		fresh, _, _ := search(b, 2, -infinity, infinity, 5, nil)
		if cached != fresh {
			t.Fatal("cached mate distance depends on old root")
		}
	}
}

func TestTranspositionState(t *testing.T) {
	b, err := boardFromFEN(startFEN)
	if err != nil {
		t.Fatal(err)
	}
	other := b
	other.fullmove++
	if tableKey(other) != tableKey(b) {
		t.Fatal("fullmove counter prevents transpositions")
	}
	for _, change := range []func(*Board){
		func(b *Board) { b.colorToMove = Black },
		func(b *Board) { b.castling = 0 },
		func(b *Board) { b.enPassant = 20 },
		func(b *Board) { b.halfmove++ },
		func(b *Board) { b.squares[48] = None },
	} {
		other = b
		change(&other)
		if tableKey(other) == tableKey(b) {
			t.Fatal("distinct search states share a key")
		}
	}
	b, err = boardFromFEN("7k/8/8/8/8/8/8/R6K w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	table := newTranspositionTable(1)
	search(b, 1, -infinity, infinity, 0, table)
	b.halfmove = 150
	score, _, ok := search(b, 1, -infinity, infinity, 0, table)
	if score != 0 || ok {
		t.Fatal("cache hid the move count draw")
	}
}

func TestTranspositionCapacity(t *testing.T) {
	table := newTranspositionTable(8)
	if len(table)*bucketSize != tableCapacity {
		t.Fatal("incorrect table capacity")
	}
	for i := range table {
		for j := 0; j < bucketSize; j++ {
			table[i].store(Board{halfmove: i*bucketSize + j}, tableEntry{depth: 2})
		}
	}
	key := Board{halfmove: tableCapacity}
	bucket := table.bucket(key)
	bucket.store(key, tableEntry{depth: 3, score: 10})
	bucket.store(key, tableEntry{depth: 1, score: 20})
	if got, ok := bucket.lookup(key); !ok || got.score != 10 {
		t.Fatal("full table failed to retain new, deeper result")
	}
}

func TestTranspositionReplacement(t *testing.T) {
	var bucket tableBucket
	var keys [bucketSize + 1]Board
	for i := range keys {
		keys[i].halfmove = i
	}
	bucket.store(keys[0], tableEntry{depth: 2, bound: exactScore})
	bucket.store(keys[1], tableEntry{depth: 2, bound: upperBound})
	for i := 2; i < bucketSize; i++ {
		bucket.store(keys[i], tableEntry{depth: i + 1, bound: lowerBound})
	}
	if _, ok := bucket.lookup(keys[bucketSize]); ok {
		t.Fatal("unrelated position in the same bucket produced a hit")
	}
	bucket.store(keys[bucketSize], tableEntry{depth: 1})
	for i, key := range keys {
		if _, ok := bucket.lookup(key); ok != (i != 1) {
			t.Fatalf("key %d present = %v, expected only the shallow bound to be replaced", i, ok)
		}
	}
}

func TestTranspositionEqualDepthRotation(t *testing.T) {
	var bucket tableBucket
	for i := 0; i < 2*bucketSize; i++ {
		bucket.store(Board{halfmove: i}, tableEntry{depth: 2})
	}
	for i := 0; i < 2*bucketSize; i++ {
		if _, ok := bucket.lookup(Board{halfmove: i}); ok != (i >= bucketSize) {
			t.Fatalf("entry %d present = %v, want only the most recent entries", i, ok)
		}
	}
}

func TestTranspositionExactScore(t *testing.T) {
	var bucket tableBucket
	key := Board{}
	bucket.store(key, tableEntry{depth: 3, bound: upperBound})
	exact := tableEntry{depth: 3, score: 10, bound: exactScore}
	bucket.store(key, exact)
	bucket.store(key, tableEntry{depth: 3, bound: lowerBound})
	if got, ok := bucket.lookup(key); !ok || got != exact {
		t.Fatal("equal-depth bound displaced an exact result")
	}
}

func TestSearchWithCollisions(t *testing.T) {
	b := position(t, startFEN)
	want, _, _ := search(b, 3, -infinity, infinity, 0, nil)
	// Force every position, including the root, to share a single bucket.
	table := make(transpositionTable, 1)
	got, best, ok := search(b, 3, -infinity, infinity, 0, table)
	if !ok || got != want {
		t.Fatalf("search with collisions scored %d, want %d", got, want)
	}
	b.makeMove(best)
	if referenceScore(b, 2, 1) != want {
		t.Fatal("search with collisions chose a suboptimal move")
	}
}
