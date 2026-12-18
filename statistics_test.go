package main

import (
	"testing"
	"time"
)

func TestSearchStatistics(t *testing.T) {
	for _, fen := range []string{startFEN, "k2r4/8/8/8/3Q4/8/8/7K b - - 0 1"} {
		b, err := boardFromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		original := b
		var reports []SearchInfo
		move, ok := Search(b, 3, func(info SearchInfo) { reports = append(reports, info) })
		if !ok || len(reports) != 3 {
			t.Fatal("missing completed depth reports")
		}
		previousNodes, previousTime := uint64(0), time.Duration(0)
		for i, info := range reports {
			if info.Depth != i+1 {
				t.Fatalf("got depth %d want %d", info.Depth, i+1)
			}
			if info.Nodes <= previousNodes {
				t.Fatalf("node count did not increase from %d to %d", previousNodes, info.Nodes)
			}
			if info.Elapsed < previousTime {
				t.Fatalf("elapsed time decreased from %v to %v", previousTime, info.Elapsed)
			}
			if len(info.PV) < 1 || len(info.PV) > info.Depth {
				t.Fatal("invalid pv length")
			}
			position := b
			for _, m := range info.PV {
				legal, err := findMove(m.String(), GenerateLegalMoves(position))
				if err != nil || legal != m {
					t.Fatal("illegal pv move")
				}
				position.makeMove(m)
			}
			previousNodes, previousTime = info.Nodes, info.Elapsed
		}
		final := reports[len(reports)-1]
		if final.PV[0] != move || final.Score != referenceScore(b, 3, 0) {
			t.Fatal("reported score or pv disagrees with search")
		}
		plain, plainOK := BestMove(b, 3)
		if plainOK != ok || plain != move {
			t.Fatal("reporting changed search result")
		}
		if b != original {
			t.Fatal("reporting changed board")
		}
		Search(b, 3, func(info SearchInfo) {
			if info.Nodes != reports[info.Depth-1].Nodes {
				t.Fatal("statistics did not reset")
			}
		})
	}
}

func TestSearchNodeCounts(t *testing.T) {
	b, _ := boardFromFEN(startFEN)
	var info SearchInfo
	Search(b, 1, func(report SearchInfo) { info = report })
	if info.Nodes != 21 {
		t.Fatalf("depth one has root plus twenty horizon nodes got %d", info.Nodes)
	}
	h := new(moveHeuristics)
	h.stats = &SearchInfo{}
	table := newTranspositionTable(1)
	searchWithOrdering(b, 1, -infinity, infinity, 0, table, h)
	before := h.stats.Nodes
	searchWithOrdering(b, 1, -infinity, infinity, 0, table, h)
	if h.stats.Nodes != before+1 {
		t.Fatal("cached visit should count one node")
	}
	b, _ = boardFromFEN("7k/8/8/3q4/8/8/8/K2R4 w - - 0 1")
	h.stats = &SearchInfo{}
	searchWithOrdering(b, 0, -infinity, infinity, 0, nil, h)
	if h.stats.Nodes <= 1 {
		t.Fatal("quiescence descendants were not counted")
	}
}

func TestSearchStatisticsTerminal(t *testing.T) {
	b, _ := boardFromFEN("7k/6Q1/5K2/8/8/8/8/8 b - - 0 1")
	var reports []SearchInfo
	_, ok := Search(b, 3, func(info SearchInfo) { reports = append(reports, info) })
	if ok || len(reports) != 1 || reports[0].Nodes != 1 || reports[0].Score != mateScore || len(reports[0].PV) != 0 {
		t.Fatal("incorrect terminal report")
	}
	Search(b, 0, func(SearchInfo) { t.Fatal("invalid depth should not report an iteration") })
}
