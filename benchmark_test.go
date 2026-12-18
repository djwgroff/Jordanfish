package main

import (
	"fmt"
	"testing"
)

var benchmarkPositions = []struct {
	name, fen string
	depth     int
}{
	{"start", startFEN, 6},
	{"kiwipete", "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", 4},
	{"endgame", "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", 6},
}

func BenchmarkSearch(b *testing.B) {
	for _, tc := range benchmarkPositions {
		b.Run(fmt.Sprintf("%s/depth%d", tc.name, tc.depth), func(b *testing.B) {
			benchmarkSearch(b, tc.fen, tc.depth)
		})
	}
}

// Depth 8 puts the transposition table under sustained replacement pressure.
func BenchmarkDeepSearch(b *testing.B) {
	benchmarkSearch(b, startFEN, 8)
}

func benchmarkSearch(b *testing.B, fen string, depth int) {
	board, err := boardFromFEN(fen)
	if err != nil {
		b.Fatal(err)
	}
	var totalNodes uint64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var final SearchInfo
		_, ok := Search(board, depth, func(info SearchInfo) {
			final = info
		})
		if !ok || final.Depth != depth {
			b.Fatalf("search stopped at depth %d, want %d", final.Depth, depth)
		}
		// Each report already includes nodes from earlier iterations.
		totalNodes += final.Nodes
	}
	b.StopTimer()
	b.ReportMetric(float64(totalNodes)/float64(b.N), "nodes/op")
	b.ReportMetric(float64(totalNodes)/b.Elapsed().Seconds(), "nodes/s")
}

func BenchmarkGenerateLegalMoves(b *testing.B) {
	for _, tc := range benchmarkPositions {
		b.Run(tc.name, func(b *testing.B) {
			board, err := boardFromFEN(tc.fen)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				GenerateLegalMoves(board)
			}
		})
	}
}

func BenchmarkPerft(b *testing.B) {
	board, err := boardFromFEN(startFEN)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if Perft(board, 3) != 8902 {
			b.Fatal("incorrect node count")
		}
	}
}

func BenchmarkBufferedMoveGeneration(b *testing.B) {
	board, err := boardFromFEN(startFEN)
	if err != nil {
		b.Fatal(err)
	}
	buffers := new(moveBuffers)
	buffers.generate(board, 0, false)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buffers.generate(board, 0, false)
	}
}
