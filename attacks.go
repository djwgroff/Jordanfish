package main

import "math/bits"

// Evaluation uses one bit per square, numbered like Board.squares (a8 = 0).
var (
	knightAttacks [64]uint64
	pawnAttacks   [2][64]uint64
	kingZones     [64]uint64
	fileRays      = newAttackLine(1, 0)
	rankRays      = newAttackLine(0, 1)
	diagonals     = newAttackLine(1, 1)
	antiDiagonals = newAttackLine(1, -1)
)

func init() {
	for sq := 0; sq < 64; sq++ {
		r, f := sq/8, sq%8
		for _, d := range knightSteps {
			if rr, ff := r+d[0], f+d[1]; onBoard(rr, ff) {
				knightAttacks[sq] |= 1 << (rr*8 + ff)
			}
		}
		for side, step := range [2]int{-1, 1} {
			for _, df := range [2]int{-1, 1} {
				if onBoard(r+step, f+df) {
					pawnAttacks[side][sq] |= 1 << ((r+step)*8 + f + df)
				}
			}
		}
		kingZones[sq] = 1 << sq
		for _, d := range directions {
			if rr, ff := r+d[0], f+d[1]; onBoard(rr, ff) {
				kingZones[sq] |= 1 << (rr*8 + ff)
			}
		}
	}
}

// Rays toward higher square numbers are indexed from bit 0, and rays toward
// lower numbers from bit 63. A zero blocker mask gives 64 in either bit scan,
// selecting an empty ray so nothing is removed.
type attackLine struct {
	higher, lower [65]uint64
}

func newAttackLine(dr, df int) (line attackLine) {
	for sq := 0; sq < 64; sq++ {
		for r, f := sq/8+dr, sq%8+df; onBoard(r, f); r, f = r+dr, f+df {
			other := r*8 + f
			line.higher[sq] |= 1 << other
			line.lower[63-other] |= 1 << sq
		}
	}
	return line
}

func (line *attackLine) attacks(sq int, occupied uint64) uint64 {
	higher, lower := line.higher[sq], line.lower[63-sq]
	higher &^= line.higher[bits.TrailingZeros64(higher&occupied)]
	lower &^= line.lower[bits.LeadingZeros64(lower&occupied)]
	return higher | lower
}

// Include the first blocker on each ray. The caller filters friendly pieces.
func pieceAttacks(kind Piece, sq int, occupied uint64) uint64 {
	if kind == Knight {
		return knightAttacks[sq]
	}
	var attacks uint64
	if kind == Rook || kind == Queen {
		attacks |= fileRays.attacks(sq, occupied) | rankRays.attacks(sq, occupied)
	}
	if kind == Bishop || kind == Queen {
		attacks |= diagonals.attacks(sq, occupied) | antiDiagonals.attacks(sq, occupied)
	}
	return attacks
}
