package main

import "time"

const (
	mateScore           = 1_000_000
	infinity            = 1_000_000_000
	bishopPairBonus     = 30
	openingPhase        = 24
	doubledPawnPenalty  = 10
	isolatedPawnPenalty = 15
)

// positive scores favor white
func evaluate(b Board) int {
	values := [7]int{0, 0, 100, 320, 330, 500, 900}
	phaseWeights := [7]int{0, 0, 0, 1, 1, 2, 4}
	phase := 0
	var pawns [2][8]int
	var pawnRanks [2][8]uint8
	for square, p := range b.squares {
		phase += phaseWeights[p.pType()]
		if p.pType() == Pawn {
			side := 0
			if p.pColor() == Black {
				side = 1
			}
			pawns[side][square%8]++
			pawnRanks[side][square%8] |= 1 << (square / 8)
		}
	}
	phase = min(phase, openingPhase)
	whiteBishops, blackBishops := 0, 0
	score := 0
	for square, p := range b.squares {
		if p == None {
			continue
		}
		tableSquare := square
		if p.pColor() == Black {
			tableSquare ^= 56 // flip ranks and keep the file
		}
		bonus := pieceSquareTables[p.pType()][tableSquare]
		if p.pType() == Pawn {
			bonus += passedPawnBonus(pawnRanks, square, p.pColor())
		}
		if p.pType() == King {
			bonus = (bonus*phase + endgameKingTable[tableSquare]*(openingPhase-phase)) / openingPhase
		}
		value := values[p.pType()] + bonus
		if p.pColor() == White {
			score += value
			if p.pType() == Bishop {
				whiteBishops++
			}
		} else {
			score -= value
			if p.pType() == Bishop {
				blackBishops++
			}
		}
	}
	if whiteBishops >= 2 {
		score += bishopPairBonus
	}
	if blackBishops >= 2 {
		score -= bishopPairBonus
	}
	return score - pawnPenalty(pawns[0]) + pawnPenalty(pawns[1])
}

func passedPawnBonus(pawns [2][8]uint8, square int, color Piece) int {
	rank, file := square/8, square%8
	enemy, advance := 1, 7-rank
	ahead := uint8((1 << rank) - 1)
	if color == Black {
		enemy, advance = 0, rank
		ahead = ^uint8((1 << (rank + 1)) - 1)
	}
	for f := max(0, file-1); f <= min(7, file+1); f++ {
		if pawns[enemy][f]&ahead != 0 {
			return 0
		}
	}
	bonuses := [8]int{0, 5, 10, 20, 35, 60, 100, 0}
	return bonuses[advance]
}

func pawnPenalty(files [8]int) int {
	penalty := 0
	for file, count := range files {
		if count == 0 {
			continue
		}
		penalty += (count - 1) * doubledPawnPenalty
		if (file == 0 || files[file-1] == 0) && (file == 7 || files[file+1] == 0) {
			penalty += count * isolatedPawnPenalty
		}
	}
	return penalty
}

// returns no move for an invalid depth or a finished position
// search ignores repetition history and optional draw claims
func BestMove(b Board, depth int) (Move, bool) {
	return Search(b, depth, nil)
}

func Search(b Board, depth int, report func(SearchInfo)) (Move, bool) {
	if depth < 1 {
		return Move{}, false
	}
	table := newTranspositionTable(depth)
	heuristics := new(moveHeuristics)
	var info SearchInfo
	if report != nil {
		heuristics.stats = &info
	}
	start := time.Now()
	var best Move
	for currentDepth := 1; currentDepth <= depth; currentDepth++ {
		score, move, ok := searchWithOrdering(b, currentDepth, -infinity, infinity, 0, table, heuristics)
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
		return quiescenceBuffered(b, alpha, beta, ply, 0, heuristics.stats, heuristics.ensureBuffers()), Move{}, false
	}
	if heuristics.stats != nil {
		heuristics.stats.Nodes++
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
	return quiescenceWithStats(b, alpha, beta, ply, extraPly, nil)
}

func quiescenceWithStats(b Board, alpha, beta, ply, extraPly int, stats *SearchInfo) int {
	return quiescenceBuffered(b, alpha, beta, ply, extraPly, stats, new(moveBuffers))
}

func quiescenceBuffered(b Board, alpha, beta, ply, extraPly int, stats *SearchInfo, buffers *moveBuffers) int {
	if stats != nil {
		stats.Nodes++
	}
	inCheck := kingAttacked(b, b.colorToMove)
	var moves []Move
	if inCheck {
		moves = buffers.generate(b, ply, false)
		if score, finished := terminalScore(b, moves, ply); finished {
			return score
		}
	} else {
		if b.insufficientMaterial() || b.halfmove >= 150 {
			return 0
		}
		moves = buffers.generate(b, ply, true)
		if len(moves) == 0 && !hasLegalMove(b) {
			return 0
		}
	}
	standPat := evaluate(b)
	// cap extensions so checking sequences cannot run indefinitely
	if extraPly >= maxQuiescencePly {
		return standPat
	}

	maximizing := b.colorToMove == White
	bestScore := standPat
	if inCheck {
		// being in check means we have to search a reply instead of standing pat
		bestScore = infinity
		if maximizing {
			bestScore = -infinity
		}
	} else if maximizing {
		if standPat >= beta {
			return standPat
		}
		alpha = max(alpha, standPat)
	} else {
		if standPat <= alpha {
			return standPat
		}
		beta = min(beta, standPat)
	}
	orderMoves(b, moves)
	for _, move := range moves {
		next := b
		next.makeMove(move)
		score := quiescenceBuffered(next, alpha, beta, ply+1, extraPly+1, stats, buffers)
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
