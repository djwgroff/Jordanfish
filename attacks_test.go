package main

import "testing"

func TestEvaluationAttackMasks(t *testing.T) {
	// The reference walks the board directly. Opposite-colored blockers
	// stop sliding attacks without contributing attacks of their own color.
	for _, p := range []Piece{White | Pawn, Black | Pawn, White | King, White | Knight, White | Bishop, White | Rook, White | Queen} {
		for _, blockers := range []uint64{0, 0x55aa55aa55aa55aa, 0x8040201008040201} {
			for from := 0; from < 64; from++ {
				var b Board
				for sq := range b.squares {
					if blockers&(1<<sq) != 0 {
						b.squares[sq] = opposite(p.pColor()) | Pawn
					}
				}
				b.squares[from] = p
				var want, got uint64
				for to := range b.squares {
					if referenceSquareAttacked(b, to, p.pColor()) {
						want |= 1 << to
					}
				}
				switch p.pType() {
				case Pawn:
					got = pawnAttacks[p.sideIndex()][from]
				case King:
					got = kingZones[from]
				default:
					got = pieceAttacks(p.pType(), from, blockers)
				}
				if got != want {
					t.Fatalf("piece %d from %d with blockers %x: got %x want %x", p, from, blockers, got, want)
				}
			}
		}
	}
}
