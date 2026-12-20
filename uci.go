package main

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
)

func runUCI(input io.Reader, output io.Writer) error {
	b, err := boardFromFEN(startFEN)
	if err != nil {
		return err
	}
	depth := 6
	// Keep the command reader responsive. Only one search may be active,
	// and each complete output line is serialized with command replies.
	var outputMu sync.Mutex
	printlnUCI := func(args ...any) {
		outputMu.Lock()
		fmt.Fprintln(output, args...)
		outputMu.Unlock()
	}
	var active *uciSearch
	finish := func(cancel bool) {
		if active == nil {
			return
		}
		if cancel || active.infinite {
			close(active.stop)
		}
		<-active.done
		active = nil
	}
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		words := strings.Fields(scanner.Text())
		if len(words) == 0 {
			continue
		}
		switch words[0] {
		case "uci":
			printlnUCI("id name Jordanfish")
			printlnUCI("option name Depth type spin default 6 min 1 max 64")
			printlnUCI("uciok")
		case "isready":
			printlnUCI("readyok")
		case "ucinewgame":
			finish(true)
			b, _ = boardFromFEN(startFEN)
		case "setoption":
			if len(words) >= 3 && words[1] == "name" && strings.EqualFold(words[2], "Depth") {
				if len(words) != 5 || words[3] != "value" {
					printlnUCI("info string use setoption name Depth value N")
					continue
				}
				value, err := parseUCIDepth(words[4])
				if err != nil {
					printlnUCI("info string", err)
					continue
				}
				depth = value
			}
		case "position":
			next, err := parseUCIPosition(words[1:])
			if err != nil {
				printlnUCI("info string", err)
				continue
			}
			finish(true)
			b = next
		case "go":
			limits, err := parseGo(words[1:], b.colorToMove, depth)
			if err != nil {
				printlnUCI("info string", err)
				continue
			}
			finish(true)
			task := &uciSearch{stop: make(chan struct{}), done: make(chan struct{}), infinite: limits.infinite}
			active = task
			start := time.Now()
			go func(board Board) {
				defer close(task.done)
				move, ok := searchLimited(board, limits, start, task.stop, func(info SearchInfo) {
					outputMu.Lock()
					writeSearchInfo(output, board.colorToMove, info)
					outputMu.Unlock()
				})
				if limits.infinite {
					<-task.stop
				}
				if ok {
					printlnUCI("bestmove", move)
				} else {
					printlnUCI("bestmove 0000")
				}
			}(b)
		case "stop":
			finish(true)
		case "quit":
			finish(true)
			return nil
		}
	}
	// Allow a finite search to finish when commands are piped to the engine.
	finish(scanner.Err() != nil)
	return scanner.Err()
}

type uciSearch struct {
	stop, done chan struct{}
	infinite   bool
}

func parseUCIDepth(s string) (int, error) {
	depth, err := strconv.Atoi(s)
	if err != nil || depth < 1 || depth > maxUCIDepth {
		return 0, fmt.Errorf("depth must be from 1 to 64")
	}
	return depth, nil
}

func parseUCIPosition(words []string) (Board, error) {
	if len(words) == 0 {
		return Board{}, fmt.Errorf("missing position")
	}
	fen, rest := startFEN, words[1:]
	switch words[0] {
	case "startpos":
	case "fen":
		if len(words) < 7 {
			return Board{}, fmt.Errorf("position fen needs all six fields")
		}
		fen, rest = strings.Join(words[1:7], " "), words[7:]
	default:
		return Board{}, fmt.Errorf("use position startpos or position fen")
	}
	b, err := boardFromFEN(fen)
	if err != nil {
		return Board{}, err
	}
	if len(rest) > 0 {
		if rest[0] != "moves" {
			return Board{}, fmt.Errorf("expected moves after position")
		}
		for _, s := range rest[1:] {
			move, err := findMove(s, GenerateLegalMoves(b))
			if err != nil {
				return Board{}, fmt.Errorf("invalid position move %s", s)
			}
			b.makeMove(move)
		}
	}
	return b, nil
}
