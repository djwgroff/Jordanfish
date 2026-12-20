package main

import (
	"fmt"
	"strconv"
	"time"
)

const (
	maxSearchDepth  = 64
	defaultMoveTime = time.Second
)

type searchLimits struct {
	depth    int
	infinite bool
	timed    bool
	target   time.Duration // stop between iterations
	maximum  time.Duration // interrupt an iteration
}

func moveTimeBudget(duration time.Duration) time.Duration {
	return duration - min(5*time.Millisecond, duration/20)
}

func defaultLimits() searchLimits {
	budget := moveTimeBudget(defaultMoveTime)
	return searchLimits{depth: maxSearchDepth, timed: true, target: budget, maximum: budget}
}

func parseSearchDepth(s string) (int, error) {
	depth, err := strconv.Atoi(s)
	if err != nil || depth < 1 || depth > maxSearchDepth {
		return 0, fmt.Errorf("depth must be from 1 to %d", maxSearchDepth)
	}
	return depth, nil
}

func parseGo(words []string, color Piece) (searchLimits, error) {
	var limits searchLimits
	var increments [2]time.Duration
	clocks := [2]time.Duration{-1, -1} // distinguish a missing clock from zero time
	moveTime := time.Duration(-1)
	movesToGo := uint64(30)
	for i := 0; i < len(words); i++ {
		name := words[i]
		switch name {
		case "infinite":
			limits.infinite = true
			continue
		case "depth", "movetime", "wtime", "btime", "winc", "binc", "movestogo":
		default:
			continue
		}
		i++
		if i == len(words) {
			return searchLimits{}, fmt.Errorf("missing %s", name)
		}
		if name == "depth" {
			depth, err := parseSearchDepth(words[i])
			if err != nil {
				return searchLimits{}, err
			}
			limits.depth = depth
			continue
		}
		n, err := strconv.ParseUint(words[i], 10, 32)
		if err != nil || name == "movestogo" && n == 0 {
			return searchLimits{}, fmt.Errorf("invalid %s", name)
		}
		ms := time.Duration(n) * time.Millisecond
		switch name {
		case "movetime":
			moveTime = ms
		case "movestogo":
			movesToGo = n
		case "wtime":
			clocks[0] = ms
		case "btime":
			clocks[1] = ms
		case "winc":
			increments[0] = ms
		case "binc":
			increments[1] = ms
		}
	}

	remaining := clocks[color.sideIndex()]
	increment := increments[color.sideIndex()]
	limits.timed = !limits.infinite && (remaining >= 0 || moveTime >= 0)
	if limits.depth == 0 {
		if !limits.timed && !limits.infinite {
			return defaultLimits(), nil
		}
		limits.depth = maxSearchDepth
	}
	if !limits.timed {
		return limits, nil
	}

	// Leave time for scheduling and sending the move, even on a short clock.
	available := remaining - min(50*time.Millisecond, remaining/10)
	if moveTime >= 0 {
		budget := moveTimeBudget(moveTime)
		if remaining >= 0 {
			budget = min(budget, available)
		}
		limits.target, limits.maximum = budget, budget
	} else {
		budget := available/time.Duration(movesToGo) + increment*3/4
		limits.target = min(available, max(time.Millisecond, budget))
		limits.maximum = min(available, 2*limits.target)
	}
	return limits, nil
}

// Avoid allocating a depth-64 search's full table on a very short clock.
func (l searchLimits) tableDepth() int {
	switch {
	case !l.timed:
		return l.depth
	case l.maximum <= 10*time.Millisecond:
		return min(l.depth, 5)
	case l.maximum <= 100*time.Millisecond:
		return min(l.depth, 6)
	default:
		return l.depth
	}
}
