package main

import "math/bits"

const (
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
	// One bit per occupied rank on each file, shared by all pawn terms.
	var pawnRanks [2][8]uint8
	for square, p := range b.squares {
		phase += phaseWeights[p.pType()]
		if p.pType() == Pawn {
			pawnRanks[p.sideIndex()][square%8] |= 1 << (square / 8)
		}
	}
	phase = min(phase, openingPhase)
	var scores, bishops [2]int
	for square, p := range b.squares {
		if p == None {
			continue
		}
		side := p.sideIndex()
		tableSquare := square
		if p.pColor() == Black {
			tableSquare ^= 56 // flip ranks and keep the file
		}
		bonus := pieceSquareTables[p.pType()][tableSquare]
		switch p.pType() {
		case Pawn:
			bonus += passedPawnBonus(pawnRanks, square, p.pColor())
		case King:
			bonus = (bonus*phase + endgameKingTable[tableSquare]*(openingPhase-phase)) / openingPhase
		case Bishop:
			bishops[side]++
		}
		scores[side] += values[p.pType()] + bonus
	}
	for side := range scores {
		if bishops[side] >= 2 {
			scores[side] += bishopPairBonus
		}
		scores[side] -= pawnPenalty(pawnRanks[side])
	}
	return scores[0] - scores[1]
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

func pawnPenalty(files [8]uint8) int {
	penalty := 0
	for file, ranks := range files {
		if ranks == 0 {
			continue
		}
		count := bits.OnesCount8(ranks)
		penalty += (count - 1) * doubledPawnPenalty
		if (file == 0 || files[file-1] == 0) && (file == 7 || files[file+1] == 0) {
			penalty += count * isolatedPawnPenalty
		}
	}
	return penalty
}
