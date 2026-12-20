package main

import (
	"bufio"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"
)

// Drive an interactive session like a GUI, synchronizing on protocol replies.
func interactiveUCI(t *testing.T) (func(string), func(string) string) {
	t.Helper()
	input, commands := io.Pipe()
	replies, output := io.Pipe()
	done := make(chan error, 1)
	lines := make(chan string, 256)
	go func() {
		err := runUCI(input, output)
		output.Close()
		input.Close()
		done <- err
	}()
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(replies)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	t.Cleanup(func() {
		commands.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("UCI did not exit")
		}
	})
	send := func(command string) {
		t.Helper()
		if _, err := io.WriteString(commands, command+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	until := func(prefix string) string {
		t.Helper()
		var transcript strings.Builder
		timeout := time.After(3 * time.Second)
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("unexpected EOF waiting for %q: %s", prefix, transcript.String())
				}
				transcript.WriteString(line + "\n")
				if strings.HasPrefix(line, prefix) {
					return transcript.String()
				}
			case <-timeout:
				t.Fatalf("timeout waiting for %q: %s", prefix, transcript.String())
			}
		}
	}
	return send, until
}

func uciTranscript(t *testing.T, input string) string {
	t.Helper()
	var output bytes.Buffer
	if err := runUCI(strings.NewReader(input), &output); err != nil {
		t.Fatal(err)
	}
	return output.String()
}

func TestUCIHandshake(t *testing.T) {
	got := uciTranscript(t, "\nuci\nisready\ndebug on\nstop\nisready\nquit\nuci\n")
	want := "id name Jordanfish\nuciok\nreadyok\nreadyok\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := uciTranscript(t, ""); got != "" {
		t.Fatal("output before handshake")
	}
}

func TestUCIPosition(t *testing.T) {
	for _, tc := range []struct{ command, fen string }{
		{"startpos moves e2e4 c7c5 g1f3", "rnbqkbnr/pp1ppppp/8/2p5/4P3/5N2/PPPP1PPP/RNBQKB1R b KQkq - 1 2"},
		{"fen r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1 moves e1g1 e8c8", "2kr3r/8/8/8/8/8/8/R4RK1 w - - 2 2"},
		{"fen 7k/8/8/3pP3/8/8/8/7K w - d6 0 2 moves e5d6", "7k/8/3P4/8/8/8/8/7K b - - 0 2"},
		{"fen 7k/P7/8/8/8/8/8/7K w - - 0 1 moves a7a8n", "N6k/8/8/8/8/8/8/7K b - - 0 1"},
	} {
		got, err := parseUCIPosition(strings.Fields(tc.command))
		if err != nil {
			t.Fatal(err)
		}
		want, err := boardFromFEN(tc.fen)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("incorrect position for %s", tc.command)
		}
	}
	for _, command := range []string{"", "bogus", "fen", "fen 8/8/8/8/8/8/8/8 w - - 0 1", "startpos garbage", "startpos moves e7e5", "startpos moves e2e4 e7e5 e2"} {
		if _, err := parseUCIPosition(strings.Fields(command)); err == nil {
			t.Fatalf("accepted invalid position %q", command)
		}
	}
}

func TestUCISearch(t *testing.T) {
	send, until := interactiveUCI(t)
	send("position fen 7k/8/8/3q4/8/8/8/K2R4 w - - 0 1")
	send("go depth 1")
	output := until("bestmove ")
	send("go depth 2")
	output += until("bestmove ")
	send("position startpos moves e2e4 e7e5 nonsense")
	send("go depth 1")
	output += until("bestmove ")
	if strings.Count(output, "bestmove d1d5\n") != 3 {
		t.Fatal(output)
	}
	if strings.Count(output, "info depth 1 ") != 3 || strings.Count(output, "info depth 2 ") != 1 {
		t.Fatal(output)
	}
	if !strings.Contains(output, "info string invalid position move nonsense\n") {
		t.Fatal(output)
	}
	for _, fen := range []string{
		"7k/6Q1/5K2/8/8/8/8/8 b - - 0 1",
		"7k/5K2/6Q1/8/8/8/8/8 b - - 0 1",
	} {
		output = uciTranscript(t, "position fen "+fen+"\ngo depth 1\n")
		if !strings.HasSuffix(output, "bestmove 0000\n") {
			t.Fatal(output)
		}
	}
}

func TestUCINewGame(t *testing.T) {
	output := uciTranscript(t, "position startpos moves e2e4\nucinewgame\nisready\ngo wtime 1000 btime 1000 depth 1\n")
	if !strings.HasPrefix(output, "readyok\ninfo depth 1 ") {
		t.Fatal(output)
	}
	b, _ := boardFromFEN(startFEN)
	lines := strings.Split(strings.TrimSpace(output), "\n")
	words := strings.Fields(lines[len(lines)-1])
	if len(words) != 2 || words[0] != "bestmove" {
		t.Fatal(output)
	}
	if _, err := findMove(words[1], GenerateLegalMoves(b)); err != nil {
		t.Fatalf("new game did not reset board: %s", output)
	}
}

func TestUCIInvalidDepth(t *testing.T) {
	input := "go depth\ngo depth -1\ngo depth 0\ngo depth 65\ngo depth nope\nisready\ngo depth 1\n"
	output := uciTranscript(t, input)
	if strings.Count(output, "info string ") != 5 || strings.Count(output, "bestmove ") != 1 || !strings.Contains(output, "readyok\ninfo depth 1 ") {
		t.Fatal(output)
	}
}

func TestUCIDefaultTimedSearch(t *testing.T) {
	// Timed searches stop as soon as they find mate. A fixed-depth search
	// would continue reporting iterations after finding the same move.
	output := uciTranscript(t, "position startpos moves f2f3 e7e5 g2g4\ngo\n")
	if strings.Count(output, "info depth ") != 1 || !strings.HasSuffix(output, "bestmove d8h4\n") {
		t.Fatal(output)
	}
}

func TestUCISearchInfoFormat(t *testing.T) {
	move, _ := parseMove("e2e4")
	for _, tc := range []struct {
		color Piece
		score int
		want  string
	}{
		{White, 123, "cp 123"},
		{Black, 123, "cp -123"},
		{White, mateScore - 1, "mate 1"},
		{Black, -mateScore + 3, "mate 2"},
		{White, -mateScore + 4, "mate -2"},
		{Black, mateScore, "mate 0"},
	} {
		var out bytes.Buffer
		writeSearchInfo(&out, tc.color, SearchInfo{Depth: 3, Score: tc.score, Nodes: 2000, Elapsed: 2 * time.Second, PV: []Move{move}})
		want := "info depth 3 score " + tc.want + " nodes 2000 time 2000 nps 1000 pv e2e4\n"
		if out.String() != want {
			t.Fatalf("got %q want %q", out.String(), want)
		}
	}
	if (SearchInfo{}).NPS() != 0 {
		t.Fatal("zero elapsed time should not divide by zero")
	}
	if (SearchInfo{Nodes: 100, Elapsed: 500 * time.Microsecond}).NPS() != 200000 {
		t.Fatal("submillisecond nps should use precise elapsed time")
	}
}

func TestUCIStatisticsPerIteration(t *testing.T) {
	output := uciTranscript(t, "position startpos\ngo depth 3\n")
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 4 {
		t.Fatal(output)
	}
	for i, line := range lines[:3] {
		words := strings.Fields(line)
		if len(words) < 14 || words[0] != "info" || words[1] != "depth" || words[2] != string(rune('1'+i)) {
			t.Fatal(line)
		}
		for _, field := range []string{" score ", " nodes ", " time ", " nps ", " pv "} {
			if !strings.Contains(line, field) {
				t.Fatalf("missing %s in %s", field, line)
			}
		}
	}
	best := strings.Fields(lines[3])
	finalPV := strings.Split(lines[2], " pv ")[1]
	if len(best) != 2 || best[0] != "bestmove" || best[1] != strings.Fields(finalPV)[0] {
		t.Fatal(output)
	}
}
