package main

import (
	"fmt"
	"strconv"
	"time"
)

const maxUCIDepth = 64

type searchLimits struct {
	depth    int
	infinite bool
	timed    bool
	target   time.Duration // stop between iterations
	maximum  time.Duration // interrupt an iteration
}

func parseGo(words []string, color Piece, defaultDepth int) (searchLimits, error) {
	limits := searchLimits{depth: defaultDepth}
	var explicitDepth bool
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
			depth, err := parseUCIDepth(words[i])
			if err != nil {
				return searchLimits{}, err
			}
			limits.depth, explicitDepth = depth, true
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
	if !explicitDepth && (limits.timed || limits.infinite) {
		limits.depth = maxUCIDepth
	}
	if !limits.timed {
		return limits, nil
	}

	// Leave time for scheduling and sending the move, even on a short clock.
	available := remaining - min(50*time.Millisecond, remaining/10)
	if moveTime >= 0 {
		budget := moveTime - min(5*time.Millisecond, moveTime/20)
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
