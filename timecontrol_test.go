package main

import (
	"strings"
	"testing"
	"time"
)

func TestGoLimits(t *testing.T) {
	const clocks = "wtime 30050 btime 12050 winc 2000 binc 400 movestogo 20"
	for _, tc := range []struct {
		args string
		side Piece
		want searchLimits
	}{
		{"", White, searchLimits{depth: 64, timed: true, target: 995 * time.Millisecond, maximum: 995 * time.Millisecond}},
		{"wtime 5000", Black, searchLimits{depth: 64, timed: true, target: 995 * time.Millisecond, maximum: 995 * time.Millisecond}},
		{"depth 4", Black, searchLimits{depth: 4}},
		{"infinite", White, searchLimits{depth: 64, infinite: true}},
		{"movetime 1000", White, searchLimits{depth: 64, timed: true, target: 995 * time.Millisecond, maximum: 995 * time.Millisecond}},
		{"movetime 0", Black, searchLimits{depth: 64, timed: true}},
		{clocks, White, searchLimits{depth: 64, timed: true, target: 3 * time.Second, maximum: 6 * time.Second}},
		{clocks, Black, searchLimits{depth: 64, timed: true, target: 900 * time.Millisecond, maximum: 1800 * time.Millisecond}},
		{"depth 8 wtime 30050", White, searchLimits{depth: 8, timed: true, target: time.Second, maximum: 2 * time.Second}},
		{"btime 100 binc 5000", Black, searchLimits{depth: 64, timed: true, target: 90 * time.Millisecond, maximum: 90 * time.Millisecond}},
		{"wtime 300 movetime 9999", White, searchLimits{depth: 64, timed: true, target: 270 * time.Millisecond, maximum: 270 * time.Millisecond}},
		{"wtime 0 winc 2000", White, searchLimits{depth: 64, timed: true}},
	} {
		got, err := parseGo(strings.Fields(tc.args), tc.side)
		if err != nil || got != tc.want {
			t.Errorf("go %s, side %d: got %+v (%v), want %+v", tc.args, tc.side, got, err, tc.want)
		}
	}
}

func TestInvalidClocks(t *testing.T) {
	for _, args := range []string{"movetime", "wtime -1", "btime invalid", "movestogo 0", "winc", "binc -1", "movetime 9999999999999999999"} {
		got := uciTranscript(t, "go "+args+"\nisready\n")
		if !strings.HasPrefix(got, "info string ") || !strings.HasSuffix(got, "readyok\n") || strings.Contains(got, "bestmove") {
			t.Errorf("go %s: %q", args, got)
		}
	}
}

func TestExpiredClock(t *testing.T) {
	for _, fen := range []string{startFEN, "7k/6Q1/5K2/8/8/8/8/8 b - - 0 1", "7k/8/8/8/8/8/8/7K w - - 0 1"} {
		out := uciTranscript(t, "position fen "+fen+"\ngo movetime 0\n")
		fields := strings.Fields(out)
		if len(fields) != 2 || fields[0] != "bestmove" {
			t.Fatal(out)
		}
		if fen == startFEN {
			if _, err := findMove(fields[1], GenerateLegalMoves(position(t, fen))); err != nil {
				t.Fatal(out)
			}
		} else if fields[1] != "0000" {
			t.Fatalf("finished position: %s", out)
		}
	}
}

func TestInterruptedIteration(t *testing.T) {
	b := position(t, startFEN)
	stop := make(chan struct{})
	var last SearchInfo
	best, ok := searchLimited(b, searchLimits{depth: 8}, time.Now(), stop, func(info SearchInfo) {
		last = info
		if info.Depth == 2 {
			close(stop)
		}
	})
	if !ok || last.Depth != 2 || len(last.PV) == 0 || best != last.PV[0] {
		t.Fatalf("returned %s after %+v", best, last)
	}

	// The deadline expires on the first quiescence node of a depth-one search.
	h := new(moveHeuristics)
	h.stats = &SearchInfo{Nodes: stopCheckInterval - 2}
	h.deadline = time.Now().Add(-time.Second)
	table := newTranspositionTable(1)
	searchWithOrdering(b, 1, -infinity, infinity, 0, table, h)
	key := tableKey(b)
	if _, cached := table.bucket(key).lookup(key); !h.aborted || cached || h.stats.Nodes != stopCheckInterval {
		t.Fatal("interrupted quiescence did not unwind cleanly")
	}
}

func TestUCIStopAndReady(t *testing.T) {
	send, until := interactiveUCI(t)
	send("go infinite")
	output := until("info depth 1 ")
	send("isready")
	output += until("readyok")
	if strings.Contains(output, "bestmove") {
		t.Fatal("infinite search ended before stop")
	}
	send("stop")
	output += until("bestmove ")
	var pv string
	for _, line := range strings.Split(output, "\n") {
		if _, moves, ok := strings.Cut(line, " pv "); ok {
			pv = strings.Fields(moves)[0]
		}
	}
	if pv == "" || !strings.HasSuffix(output, "bestmove "+pv+"\n") {
		t.Fatal(output)
	}
	send("stop")
	send("position startpos moves f2f3 e7e5 g2g4")
	send("go depth 1")
	if got := until("bestmove "); !strings.HasSuffix(got, "bestmove d8h4\n") {
		t.Fatal(got)
	}
	send("quit")
}

func TestUCIMoveTime(t *testing.T) {
	send, until := interactiveUCI(t)
	send("go movetime 100")
	out := until("bestmove ")
	if !strings.Contains(out, "info depth 2 ") || strings.Contains(out, "bestmove 0000") {
		t.Fatal(out)
	}
}
