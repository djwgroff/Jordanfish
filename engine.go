package main

import "time"

const (
	mateScore         = 1_000_000
	infinity          = 1_000_000_000
	stopCheckInterval = 128
)

// returns no move for an invalid depth or a finished position
// search ignores repetition history and optional draw claims
func BestMove(b Board, depth int) (Move, bool) {
	return Search(b, depth, nil)
}

func Search(b Board, depth int, report func(SearchInfo)) (Move, bool) {
	return searchLimited(b, searchLimits{depth: depth}, time.Now(), nil, report)
}

// Only the search goroutine updates this state. An interrupted subtree must
// unwind without updating the table, move ordering, or completed depth.
type searchControl struct {
	stats    *SearchInfo
	stop     <-chan struct{}
	deadline time.Time
	aborted  bool
}

func (c *searchControl) shouldStop() bool {
	select {
	case <-c.stop:
		return true
	default:
		return !c.deadline.IsZero() && !time.Now().Before(c.deadline)
	}
}

func (c *searchControl) visitNode() bool {
	if c == nil || c.stats == nil {
		return true
	}
	c.stats.Nodes++
	// Amortize clock reads over a small batch of nodes, including quiescence.
	if c.stats.Nodes%stopCheckInterval == 0 && c.shouldStop() {
		c.aborted = true
		return false
	}
	return true
}

func searchLimited(b Board, limits searchLimits, start time.Time, stop <-chan struct{}, report func(SearchInfo)) (Move, bool) {
	if limits.depth < 1 {
		return Move{}, false
	}
	heuristics := new(moveHeuristics)
	var info SearchInfo
	if report != nil || stop != nil || limits.timed {
		heuristics.stats = &info
	}
	heuristics.stop = stop
	if limits.timed {
		heuristics.deadline = start.Add(limits.maximum)
	}
	var table transpositionTable
	if !heuristics.shouldStop() {
		table = newTranspositionTable(limits.tableDepth())
	}
	var best Move
	for currentDepth := 1; currentDepth <= limits.depth; currentDepth++ {
		if heuristics.shouldStop() {
			break
		}
		score, move, ok := searchWithOrdering(b, currentDepth, -infinity, infinity, 0, table, heuristics)
		if heuristics.aborted {
			break
		}
		if report != nil {
			info.Depth, info.Score = currentDepth, score
			info.PV = nil
			if ok {
				info.PV = principalVariation(b, move, currentDepth, table)
			}
			info.Elapsed = time.Since(start)
			report(info)
		}
		if !ok {
			return Move{}, false
		}
		best = move
		if limits.timed && (time.Since(start) >= limits.target || abs(score) >= mateScore-1024) {
			break
		}
	}
	if best == (Move{}) {
		// A zero clock or immediate stop can preempt even depth one.
		moves := GenerateLegalMoves(b)
		if _, finished := terminalScore(b, moves, 0); finished {
			return Move{}, false
		}
		return moves[0], true
	}
	return best, true
}

func minimax(b Board, depth, alpha, beta, ply int) (int, Move, bool) {
	return search(b, depth, alpha, beta, ply, newTranspositionTable(depth))
}

func search(b Board, depth, alpha, beta, ply int, table transpositionTable) (int, Move, bool) {
	return searchWithOrdering(b, depth, alpha, beta, ply, table, new(moveHeuristics))
}

func searchWithOrdering(b Board, depth, alpha, beta, ply int, table transpositionTable, heuristics *moveHeuristics) (int, Move, bool) {
	if depth == 0 {
		return quiescenceBuffered(b, alpha, beta, ply, 0, &heuristics.searchControl, heuristics.ensureBuffers()), Move{}, false
	}
	if !heuristics.visitNode() {
		return 0, Move{}, false
	}
	key := tableKey(b)
	bucket := table.bucket(key)
	entry, cached := bucket.lookup(key)
	if cached && entry.depth >= depth {
		score := scoreFromTable(entry.score, ply)
		if entry.bound == exactScore || entry.bound == lowerBound && score >= beta || entry.bound == upperBound && score <= alpha {
			return score, entry.move, true
		}
	}
	originalAlpha, originalBeta := alpha, beta
	moves := heuristics.ensureBuffers().generate(b, ply, false)
	if score, finished := terminalScore(b, moves, ply); finished {
		return score, Move{}, false
	}
	heuristics.order(b, moves, ply)
	if cached {
		for i, move := range moves {
			if move == entry.move {
				moves[0], moves[i] = moves[i], moves[0]
				break
			}
		}
	}

	maximizing := b.colorToMove == White
	bestScore := infinity
	if maximizing {
		bestScore = -infinity
	}
	best := moves[0]
	for _, move := range moves {
		next := b
		next.makeMove(move)
		score, _, _ := searchWithOrdering(next, depth-1, alpha, beta, ply+1, table, heuristics)
		if heuristics.aborted {
			return 0, Move{}, false
		}
		if maximizing {
			if score > bestScore {
				bestScore, best = score, move
			}
			alpha = max(alpha, bestScore)
		} else {
			if score < bestScore {
				bestScore, best = score, move
			}
			beta = min(beta, bestScore)
		}
		if alpha >= beta {
			heuristics.recordCutoff(b, move, depth, ply)
			break
		}
	}
	bound := exactScore
	if bestScore <= originalAlpha {
		bound = upperBound
	} else if bestScore >= originalBeta {
		bound = lowerBound
	}
	bucket.store(key, tableEntry{depth, scoreToTable(bestScore, ply), bound, best})
	return bestScore, best, true
}

func terminalScore(b Board, moves []Move, ply int) (int, bool) {
	if len(moves) == 0 {
		if kingAttacked(b, b.colorToMove) {
			if b.colorToMove == White {
				return -mateScore + ply, true
			}
			return mateScore - ply, true
		}
		return 0, true
	}
	if b.insufficientMaterial() || b.halfmove >= 150 {
		return 0, true
	}
	return 0, false
}

const maxQuiescencePly = 16

func quiescence(b Board, alpha, beta, ply, extraPly int) int {
	return quiescenceBuffered(b, alpha, beta, ply, extraPly, nil, new(moveBuffers))
}

func quiescenceBuffered(b Board, alpha, beta, ply, extraPly int, control *searchControl, buffers *moveBuffers) int {
	if !control.visitNode() {
		return 0
	}
	maximizing := b.colorToMove == White
	bestScore := infinity
	var moves []Move
	if kingAttacked(b, b.colorToMove) {
		// A side in check must search evasions, including quiet moves.
		moves = buffers.generate(b, ply, false)
		if score, finished := terminalScore(b, moves, ply); finished {
			return score
		}
		if extraPly >= maxQuiescencePly {
			return evaluate(b)
		}
		if maximizing {
			bestScore = -infinity
		}
	} else {
		if b.insufficientMaterial() || b.halfmove >= 150 {
			return 0
		}
		standPat := evaluate(b)
		cutoff := maximizing && standPat >= beta || !maximizing && standPat <= alpha
		if !cutoff && extraPly < maxQuiescencePly {
			moves = buffers.generate(b, ply, true)
		}
		if len(moves) == 0 {
			// Even at a cutoff, stalemate takes precedence over standing pat.
			if !hasLegalMove(b) {
				return 0
			}
			return standPat
		}
		bestScore = standPat
		if maximizing {
			alpha = max(alpha, standPat)
		} else {
			beta = min(beta, standPat)
		}
	}
	orderMoves(b, moves)
	for _, move := range moves {
		next := b
		next.makeMove(move)
		score := quiescenceBuffered(next, alpha, beta, ply+1, extraPly+1, control, buffers)
		if control != nil && control.aborted {
			return 0
		}
		if maximizing {
			bestScore = max(bestScore, score)
			alpha = max(alpha, bestScore)
		} else {
			bestScore = min(bestScore, score)
			beta = min(beta, bestScore)
		}
		if alpha >= beta {
			break
		}
	}
	return bestScore
}
