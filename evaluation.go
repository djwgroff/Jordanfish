package main

import "math/bits"

const (
	bishopPairBonus     = 30
	openingPhase        = 24
	doubledPawnPenalty  = 10
	isolatedPawnPenalty = 15
	rookOpenFileBonus   = 20
	rookSemiOpenBonus   = 10
)

// Centipawns per reachable square, relative to typical mobility for the piece.
var mobilityWeight = [7]int{Knight: 4, Bishop: 3, Rook: 2, Queen: 1}
var mobilityBase = [7]int{Knight: 4, Bishop: 6, Rook: 7, Queen: 12}
var kingAttackWeight = [7]int{Pawn: 4, Knight: 5, Bishop: 5, Rook: 7, Queen: 9}

// positive scores favor white
func evaluate(b Board) int {
	values := [7]int{0, 0, 100, 320, 330, 500, 900}
	phaseWeights := [7]int{0, 0, 0, 1, 1, 2, 4}
	phase := 0
	// One bit per occupied rank on each file, shared by all pawn terms.
	var pawnRanks [2][8]uint8
	var pieces, pawnControl, kingZone [2]uint64
	for square, p := range b.squares {
		if p == None {
			continue
		}
		side := p.sideIndex()
		pieces[side] |= 1 << square
		phase += phaseWeights[p.pType()]
		switch p.pType() {
		case Pawn:
			pawnRanks[side][square%8] |= 1 << (square / 8)
			pawnControl[side] |= pawnAttacks[side][square]
		case King:
			kingZone[side] = kingZones[square]
		}
	}
	phase = min(phase, openingPhase)
	occupied := pieces[0] | pieces[1]
	var scores, bishops, safety [2]int
	var passers [2][8]uint8
	for remaining := occupied; remaining != 0; remaining &= remaining - 1 {
		square := bits.TrailingZeros64(remaining)
		p := b.squares[square]
		side := p.sideIndex()
		tableSquare := square
		if p.pColor() == Black {
			tableSquare ^= 56 // flip ranks and keep the file
		}
		bonus := pieceSquareTables[p.pType()][tableSquare]
		switch p.pType() {
		case Pawn:
			if passed := passedPawnBonus(pawnRanks, square, p.pColor()); passed > 0 {
				bonus += passed
				// Only the front passer on a doubled file can form a pair.
				file := square % 8
				passers[side][file] = max(passers[side][file], uint8(7-tableSquare/8))
			}
		case King:
			bonus = (bonus*phase + endgameKingTable[tableSquare]*(openingPhase-phase)) / openingPhase
			safety[side] += kingShelter(pawnRanks, square, side)
		default:
			kind := p.pType()
			switch kind {
			case Bishop:
				bishops[side]++
			case Rook:
				bonus += rookFileBonus(pawnRanks, square%8, side)
			}
			// Share the attack map between mobility and pressure on the enemy king.
			targets := pieceAttacks(kind, square, occupied) &^ pieces[side]
			mobile := bits.OnesCount64(targets &^ pawnControl[1-side])
			bonus += (mobile - mobilityBase[kind]) * mobilityWeight[kind]
			safety[1-side] -= bits.OnesCount64(targets&kingZone[1-side]) * kingAttackWeight[kind]
		}
		scores[side] += values[p.pType()] + bonus
	}
	for side := range scores {
		if bishops[side] >= 2 {
			scores[side] += bishopPairBonus
		}
		scores[side] -= pawnPenalty(pawnRanks[side])
		scores[side] += connectedPassedPawnBonus(passers[side])
		safety[side] -= bits.OnesCount64(pawnControl[1-side]&kingZone[side]) * kingAttackWeight[Pawn]
		scores[side] += safety[side] * phase / openingPhase
	}
	return scores[0] - scores[1]
}

func rookFileBonus(pawns [2][8]uint8, file, side int) int {
	if pawns[side][file] != 0 {
		return 0
	}
	if pawns[1-side][file] != 0 {
		return rookSemiOpenBonus
	}
	return rookOpenFileBonus
}

// Count each adjacent pair once, using the less advanced pawn's rank.
// Zero means no passer. Both colors advance from 1 (starting rank) to 6.
func connectedPassedPawnBonus(passers [8]uint8) int {
	if passers == [8]uint8{} {
		return 0
	}
	bonuses := [8]int{0, 10, 15, 20, 25, 35, 45, 0}
	score := 0
	for file := 1; file < len(passers); file++ {
		left, right := passers[file-1], passers[file]
		if left != 0 && right != 0 && abs(int(left)-int(right)) <= 1 {
			score += bonuses[min(left, right)]
		}
	}
	return score
}

// Look one and two ranks ahead on the three files around the king. At the
// board edge, shift the window inward so a corner king still has three files.
func kingShelter(pawns [2][8]uint8, square, side int) int {
	center := min(6, max(1, square%8))
	near := uint8(1 << (square / 8))
	var far uint8
	if side == 0 {
		near >>= 1
		far = near >> 1
	} else {
		near <<= 1
		far = near << 1
	}
	score := 0
	for f := center - 1; f <= center+1; f++ {
		switch {
		case pawns[side][f]&near != 0:
			score += 10
		case pawns[side][f]&far != 0:
			score += 5
		case pawns[0][f]|pawns[1][f] == 0:
			score -= 6
		}
	}
	return score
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
