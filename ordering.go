package main

const historyLimit = 16384

type moveHeuristics struct {
	killers [128][2]Move
	history [2][64][64]int
	stats   *SearchInfo
	buffers *moveBuffers
}

func isQuietMove(b Board, m Move) bool {
	return b.squares[m.to] == None && !m.isEnPassant && m.promotion == None
}

func (h *moveHeuristics) recordCutoff(b Board, m Move, depth, ply int) {
	if !isQuietMove(b, m) {
		return
	}
	if ply >= 0 && ply < len(h.killers) && h.killers[ply][0] != m {
		h.killers[ply][1] = h.killers[ply][0]
		h.killers[ply][0] = m
	}
	score := &h.history[b.colorToMove.sideIndex()][m.from][m.to]
	*score = min(historyLimit, *score+depth*depth)
}

func (h *moveHeuristics) score(b *Board, m Move, ply int) int {
	if tactical := moveOrderScore(b, m); tactical > 0 {
		return 3*historyLimit + tactical
	}
	if ply >= 0 && ply < len(h.killers) {
		if m == h.killers[ply][0] {
			return 2*historyLimit + 2
		}
		if m == h.killers[ply][1] {
			return 2*historyLimit + 1
		}
	}
	return h.history[b.colorToMove.sideIndex()][m.from][m.to]
}

func (h *moveHeuristics) order(b Board, moves []Move, ply int) {
	sortMoves(moves, func(m Move) int {
		return h.score(&b, m, ply)
	})
}

func orderMoves(b Board, moves []Move) {
	sortMoves(moves, func(m Move) int {
		return moveOrderScore(&b, m)
	})
}

// Score each move once. Stable insertion sort keeps tied moves in generation
// order and only shifts moves that have a lower score.
func sortMoves(moves []Move, score func(Move) int) {
	if len(moves) < 2 {
		return
	}
	var small [64]int
	scores := small[:]
	if len(moves) > len(scores) {
		scores = make([]int, len(moves))
	}
	for i, move := range moves {
		value := score(move)
		j := i
		for j > 0 && scores[j-1] < value {
			scores[j] = scores[j-1]
			moves[j] = moves[j-1]
			j--
		}
		scores[j] = value
		moves[j] = move
	}
}

// Promotions first, then most valuable victim and least valuable attacker.
func moveOrderScore(b *Board, m Move) int {
	ranks := [7]int{0, 6, 1, 2, 3, 4, 5}
	victim := b.squares[m.to].pType()
	if m.isEnPassant {
		victim = Pawn
	}
	score := 0
	if victim != None {
		score = 10*ranks[victim] - ranks[b.squares[m.from].pType()]
	}
	if m.promotion != None {
		score += 100 + ranks[m.promotion]
	}
	return score
}
