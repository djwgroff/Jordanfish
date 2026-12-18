package main

const (
	tableCapacity = 1 << 16
	bucketSize    = 8
)

type scoreBound byte

const (
	exactScore scoreBound = iota
	lowerBound
	upperBound
)

type tableEntry struct {
	depth int
	score int
	bound scoreBound
	move  Move
}

type tableSlot struct {
	key Board
	tableEntry
}

type tableBucket struct {
	slots [bucketSize]tableSlot
	next  int
}

type transpositionTable []tableBucket

func newTranspositionTable(depth int) transpositionTable {
	// Scale the allocation for shallow searches. Keep the bucket count a
	// power of two so indexing needs only a mask.
	capacity := bucketSize
	for d := 1; d < depth && capacity < tableCapacity; d++ {
		capacity *= 4
	}
	return make(transpositionTable, min(capacity, tableCapacity)/bucketSize)
}

func tableKey(b Board) Board {
	b.fullmove = 0
	return b
}

// mate distances need to be relative to the cached position rather than the root
func scoreToTable(score, ply int) int {
	if score >= mateScore-1024 {
		return score + ply
	}
	if score <= -mateScore+1024 {
		return score - ply
	}
	return score
}

func scoreFromTable(score, ply int) int {
	return scoreToTable(score, -ply)
}

// The hash only selects a bucket. Hits require the entire position to match.
func (table transpositionTable) bucket(key Board) *tableBucket {
	if len(table) == 0 {
		return nil
	}
	// FNV-1a over the pieces, followed by the remaining search state.
	hash := uint32(2166136261)
	for _, piece := range key.squares {
		hash = (hash ^ uint32(piece)) * 16777619
	}
	hash = (hash ^ uint32(key.colorToMove) ^ uint32(key.castling)<<8) * 16777619
	hash = (hash ^ uint32(key.enPassant)) * 16777619
	hash = (hash ^ uint32(key.halfmove)) * 16777619
	return &table[int(hash^(hash>>16))&(len(table)-1)]
}

func (bucket *tableBucket) lookup(key Board) (tableEntry, bool) {
	if bucket == nil {
		return tableEntry{}, false
	}
	for i := range bucket.slots {
		slot := &bucket.slots[i]
		if slot.depth == 0 {
			break // slots fill in order and are never cleared
		}
		if slot.key == key {
			return slot.tableEntry, true
		}
	}
	return tableEntry{}, false
}

func (e tableEntry) strongerThan(other tableEntry) bool {
	return e.depth > other.depth ||
		e.depth == other.depth && e.bound == exactScore && other.bound != exactScore
}

func (bucket *tableBucket) store(key Board, entry tableEntry) {
	if bucket == nil {
		return
	}
	// Replace the weakest position, leaving one slot for recent work even
	// when all the other positions were searched more deeply.
	// Rotate the starting slot so equally valuable entries take turns.
	victim := bucket.next
	for offset := 0; offset < bucketSize; offset++ {
		i := (bucket.next + offset) % bucketSize
		slot := &bucket.slots[i]
		if slot.depth != 0 && slot.key == key {
			if !slot.strongerThan(entry) {
				slot.tableEntry = entry
			}
			return
		}
		if bucket.slots[victim].strongerThan(slot.tableEntry) {
			victim = i
		}
	}
	bucket.slots[victim] = tableSlot{key, entry}
	bucket.next = (victim + 1) % bucketSize
}
