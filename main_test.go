package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestTerminal(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"e2\ni2a3\ne2e4\nquit\n", "Black>"},
		{"", "White>"},
		{"draw\ne2e4\ndraw\n", "Draw by agreement."},
		{"draw\ne2e4\ne7e5\ndraw\ng1f3\ndraw\n", "Draw by agreement."},
		{"resign\n", "White resigns. Black wins."},
		{"f2f3\ne7e5\ng2g4\nengine\n", "Engine plays d8h4"},
		{"engine 1\nquit\n", "Engine plays"},
		{"engine 0\nquit\n", "depth must be from 1 to 64"},
		{"f2f3\ne7e5\ng2g4\nd8h4\n", "Checkmate. Black wins."},
		{"g1f3\ng8f6\nf3g1\nf6g8\ng1f3\ng8f6\nf3g1\nclaim f6g8\n", "Draw claimed by threefold repetition."},
		{strings.Repeat("g1f3\ng8f6\nf3g1\nf6g8\n", 4), "Draw by fivefold repetition."},
	} {

		file, err := os.CreateTemp(t.TempDir(), "transcript")
		if err != nil {
			t.Fatal(err)
		}
		original := os.Stdout
		os.Stdout = file
		func() { defer func() { os.Stdout = original }(); err = play(strings.NewReader(tc.input)) }()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		out, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(out), tc.want) {
			t.Fatalf("missing %q in transcript", tc.want)
		}
	}
}
