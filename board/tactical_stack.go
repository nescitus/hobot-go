package board

import (
	"math/bits"
	"sync"
)

// The depth guard resolves search exhaustion conservatively as "not proven
// captured", rather than incorrectly declaring a ladder successful.
const tacticalDepthLimit = 64

// Reusable position stack for tactical reading. Extra slots accommodate
// outer detectors that play a move before entering the ladder reader.
// Each recursive level uses a separate slot; alternative moves reuse it.
type tacticalPositionStack struct {
	positions [tacticalDepthLimit + 4]Position
}

// Borrow once per outer tactical search, not per recursive move.
// Independent calls never share a simultaneously borrowed stack.
var tacticalStackPool = sync.Pool{
	New: func() any { return new(tacticalPositionStack) },
}

func borrowTacticalStack() *tacticalPositionStack {
	return tacticalStackPool.Get().(*tacticalPositionStack)
}

// CopyTacticalFrom copies position metadata and the occupied prefix
// of the liberty array into a reusable scratch position.
// Inactive liberty rows may retain stale data; newBlock clears them
// before activation. Do not rely on inactive rows being zero.
func (p *Position) CopyTacticalFrom(src *Position) {
	p.positionCore = src.positionCore

	// Block zero is reserved and always included.
	limit := 1
	for i := len(src.freeBlocks) - 1; i >= 0; i-- {
		if used := ^src.freeBlocks[i]; used != 0 {
			limit = i*64 + bits.Len64(used)
			break
		}
	}

	copy(p.Libs[:limit], src.Libs[:limit])
}

func (s *tacticalPositionStack) copyAt(p *Position, slot int) *Position {
	work := &s.positions[slot]
	work.CopyTacticalFrom(p)
	return work
}
