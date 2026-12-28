package board

// IsBasicNet reports whether a one- or two-stone block
// with two liberties is caught in a basic net.
//
// This is a local tactical heuristic, not a proof of capture.
func (p *Position) IsBasicNet(pt int) bool {
	if !p.Valid(pt) {
		return false
	}

	b := p.Block[pt]
	if b == 0 || p.NLibs[b] != 2 || p.BSize[b] > 2 {
		return false
	}

	color := p.Color[pt]
	enemy := Other(color)

	l1, l2 := p.TwoLiberties(b)
	if l1 == Pass || l2 == Pass {
		return false
	}

	// All attacking blocks directly adjacent to
	// the caught stones must have at least three liberties.
	head := p.BlockHead[b]
	stone := head

	for {
		for _, d := range Offsets {
			n := int(stone) + d

			if p.Color[n] == enemy &&
				p.NLibs[p.Block[n]] <= 2 {
				return false
			}
		}

		stone = p.NextStone[stone]
		if stone == head {
			break
		}
	}

	// Also examine attacking stones surrounding
	// the two escape points.
	// This includes diagonal netting stones.
	for _, lib := range [2]int{l1, l2} {
		for _, d := range Offsets {
			n := lib + d

			if p.Color[n] == enemy &&
				p.NLibs[p.Block[n]] <= 2 {
				return false
			}
		}
	}

	// Neither liberty should offer an effective escape.
	// Borrow only after the inexpensive geometric tests pass.
	// Both alternatives can reuse the same scratch position.
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)

	for _, lib := range [2]int{l1, l2} {
		work := stack.copyAt(p, 0)

		// Examine the defender's move even if the
		// attacker is currently to play.
		if work.ToPlay != color {
			work.ToPlay = color
			work.Ko = Pass
		}

		// An illegal extension is not an escape.
		if !work.IsLegal(lib) {
			continue
		}

		captures := work.Captures[color&1]

		if !work.PlayFast(lib) {
			continue
		}

		newBlock := work.Block[lib]
		if newBlock == 0 {
			continue
		}

		// The defender gains liberties.
		if work.NLibs[newBlock] > 2 {
			return false
		}

		// The defender captures attacking stones.
		if work.Captures[color&1] > captures {
			return false
		}

		// The defender connects to another friendly block.
		// Leave such cases to other tactical detectors.
		if work.BSize[newBlock] > p.BSize[b]+1 {
			return false
		}

		// The extension threatens to capture part
		// of the surrounding net.
		if len(work.neighborAtariBlocks(newBlock)) > 0 {
			return false
		}
	}

	return true
}

// CreatedNet returns the number of enemy stones newly
// caught in basic nets by move.
//
// p is the position before the attacking move.
// after is the position after the attacking move.
func (p *Position) CreatedNet(after *Position, move int) int {
	if !p.Valid(move) || p.Color[move] != Empty {
		return 0
	}

	if after.Color[move] != p.ToPlay {
		return 0
	}

	attacker := after.Block[move]

	if attacker == 0 || after.NLibs[attacker] <= 2 {
		return 0
	}

	enemy := Other(p.ToPlay)

	// A netting move need not touch the caught block.
	// Inspect points within Manhattan distance two.
	offsets := [...]int{
		-W, 1, W, -1,
		-2 * W, 2, 2 * W, -2,
		-W - 1, -W + 1,
		W - 1, W + 1,
	}

	var seen [MaxBlocks]bool
	caught := 0

	for _, d := range offsets {
		pt := move + d

		if !after.Valid(pt) || after.Color[pt] != enemy {
			continue
		}

		b := after.Block[pt]

		if b == 0 || seen[b] {
			continue
		}

		seen[b] = true

		if after.BSize[b] > 2 || after.NLibs[b] != 2 {
			continue
		}

		if !after.IsBasicNet(pt) {
			continue
		}

		// Do not reward moves that merely preserve
		// an already existing net.
		if p.IsBasicNet(pt) {
			continue
		}

		caught += int(after.BSize[b])
	}

	return caught
}

const looseNetDepth = 3

// IsLooseNet reports whether a block with two or three
// liberties is contained within a loose net.
//
// The defender is allowed several consecutive extensions
// without an attacking reply.
//
// This is a bounded tactical heuristic, not a proof of capture.
func (p *Position) IsLooseNet(pt int) bool {
	if !p.Valid(pt) {
		return false
	}

	b := p.Block[pt]
	if b == 0 {
		return false
	}

	nlibs := p.NLibs[b]
	if nlibs < 2 || nlibs > 3 {
		return false
	}

	color := p.Color[pt]
	enemy := Other(color)

	// Surrounding attacking blocks must have more
	// liberties than the contained block.
	head := p.BlockHead[b]
	stone := head

	for {
		for _, d := range Offsets {
			n := int(stone) + d

			if p.Color[n] == enemy &&
				p.NLibs[p.Block[n]] <= nlibs {
				return false
			}
		}

		stone = p.NextStone[stone]
		if stone == head {
			break
		}
	}

	// Also examine the stones surrounding the escape points.
	l1, l2, l3 := p.ThreeLiberties(b)

	for _, lib := range [3]int{l1, l2, l3} {
		if lib == Pass {
			continue
		}

		for _, d := range Offsets {
			n := lib + d

			if p.Color[n] == enemy &&
				p.NLibs[p.Block[n]] <= nlibs {
				return false
			}
		}
	}

	return p.looseNetContained(pt, looseNetDepth)
}

// looseNetContained tests all possible sequences of
// defensive extensions up to the specified depth.
//
// Return false as soon as any branch offers an escape.
func (p *Position) looseNetContained(pt, depth int) bool {
	// Borrow once for the whole recursive read.
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)

	return p.looseNetContainedStack(pt, depth, stack, 0)
}

// Each recursive level uses its own scratch position, while sibling
// extensions reuse the same slot. The parent position remains untouched.
func (p *Position) looseNetContainedStack(pt, depth int, stack *tacticalPositionStack, slot int) bool {
	b := p.Block[pt]

	if b == 0 {
		return false
	}

	nlibs := p.NLibs[b]

	if nlibs == 0 || nlibs > 3 {
		return false
	}

	if depth == 0 {
		return true
	}

	color := p.Color[pt]
	size := p.BSize[b]

	l1, l2, l3 := p.ThreeLiberties(b)

	for _, lib := range [3]int{l1, l2, l3} {
		if lib == Pass {
			continue
		}

		work := stack.copyAt(p, slot)

		// Give the defender another move, effectively
		// allowing the attacker to pass.
		if work.ToPlay != color {
			work.ToPlay = color
			work.Ko = Pass
		}

		// Do not classify ko-dependent positions as nets.
		if lib == work.Ko {
			return false
		}

		captures := work.Captures[color&1]

		if !work.PlayFast(lib) {
			continue
		}

		newBlock := work.Block[lib]

		if newBlock == 0 {
			continue
		}

		// The defender has broken out of the net.
		if work.NLibs[newBlock] > 3 {
			return false
		}

		// The defender captures part of the surrounding net.
		if work.Captures[color&1] > captures {
			return false
		}

		// The defender connects to another friendly block.
		if work.BSize[newBlock] > size+1 {
			return false
		}

		// The defender threatens part of the surrounding net.
		if len(work.neighborAtariBlocks(newBlock)) > 0 {
			return false
		}

		// A block that can now be captured immediately
		// does not require further reading.
		if work.NLibs[newBlock] == 1 {
			at := work.FirstLiberty(newBlock)

			if at != Pass && work.IsLegal(at) {
				continue
			}
		}

		// Continue examining escape attempts.
		if !work.looseNetContainedStack(lib, depth-1, stack, slot+1) {
			return false
		}
	}

	return true
}

// CreatedLooseNet returns the number of enemy stones newly
// contained in loose nets by move.
//
// p is the position before the attacking move.
// after is the position after the attacking move.
func (p *Position) CreatedLooseNet(after *Position, move int) int {
	if !p.Valid(move) || p.Color[move] != Empty {
		return 0
	}

	if after.Color[move] != p.ToPlay {
		return 0
	}

	attacker := after.Block[move]

	if attacker == 0 || after.NLibs[attacker] <= 3 {
		return 0
	}

	enemy := Other(p.ToPlay)

	// A netting move need not touch the caught block.
	// Inspect points within Manhattan distance two.
	offsets := [...]int{
		-W, 1, W, -1,
		-2 * W, 2, 2 * W, -2,
		-W - 1, -W + 1,
		W - 1, W + 1,
	}

	var seen [MaxBlocks]bool
	caught := 0

	for _, d := range offsets {
		pt := move + d

		if !after.Valid(pt) || after.Color[pt] != enemy {
			continue
		}

		b := after.Block[pt]

		if b == 0 || seen[b] {
			continue
		}

		seen[b] = true

		nlibs := after.NLibs[b]

		if nlibs < 2 || nlibs > 3 {
			continue
		}

		if !after.IsLooseNet(pt) {
			continue
		}

		// Do not reward preserving an existing net,
		// including a tighter basic net.
		if p.IsBasicNet(pt) || p.IsLooseNet(pt) {
			continue
		}

		caught += int(after.BSize[b])
	}

	return caught
}
