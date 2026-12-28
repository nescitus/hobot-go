package board

// readLadderAttack attempts to prove that the attacker (p.ToPlay) can capture
// the group at pt, currently having precisely two liberties. Returns a move
// that forces capture, or Pass if capture is not proven.
func (p *Position) readLadderAttack(pt int, depth int) int {
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)
	return p.readLadderAttackStack(pt, depth, stack, 0)
}

func (p *Position) readLadderAttackStack(pt, depth int, stack *tacticalPositionStack, slot int) int {
	if depth >= tacticalDepthLimit || !p.Valid(pt) || p.Block[pt] == 0 {
		return Pass
	}
	b := p.Block[pt]
	if p.NLibs[b] != 2 {
		return Pass
	}

	l1, l2 := p.TwoLiberties(b)
	if l2 == Pass {
		return Pass
	}

	// Retain the C program's move-ordering shortcuts.
	if p.EmptyNeighborCount(l1) == 3 {
		l1, l2 = Pass, l1
	} else if p.EmptyNeighborCount(l2) == 3 {
		l1 = Pass
	} else if p.lineHeight(l1) == 0 {
		l1, l2 = l2, l1
	}
	tryAttack := func(at int) bool {
		work := stack.copyAt(p, slot)
		if !work.PlayFast(at) {
			return false
		}
		// The target's disappearance means that the attack has already won.
		if work.Color[pt] == Empty {
			return true
		}
		inAtari, hasDefense := work.fixAtariRecursiveStack(pt, depth+1, stack, slot+1)
		return inAtari && !hasDefense
	}
	
	if l1 != Pass && tryAttack(l1) {
		return l1
	}
	if tryAttack(l2) {
		return l2
	}
	return Pass
}

func (p *Position) fixAtariRecursive(pt int, depth int) (bool, bool) {
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)
	return p.fixAtariRecursiveStack(pt, depth, stack, 0)
}

func (p *Position) fixAtariRecursiveStack(pt, depth int, stack *tacticalPositionStack, slot int) (bool, bool) {

	if depth >= tacticalDepthLimit || !p.Valid(pt) || p.Block[pt] == 0 {
		return false, false
	}

	b := p.Block[pt]

	if p.NLibs[b] != 1 {
		return false, false
	}

	l := p.FirstLiberty(b)

	if l == Pass {
		return false, false
	}

	// Attacking an opponent's block.
	if p.Color[pt] == Other(p.ToPlay) {
		return true, p.IsLegal(l)
	}

	// Defending our own block.
	// Under the existing tactical semantics, any legal
	// countercapture is sufficient to establish a defense.
	for _, enemyBlock := range p.neighborAtariBlocks(b) {
		attack := p.FirstLiberty(enemyBlock)

		if attack != Pass && p.IsLegal(attack) {
			return true, true
		}
	}

	// No countercapture exists. Test the direct extension.
	work := stack.copyAt(p, slot)
	if !work.PlayFast(l) {
		return true, false
	}

	newBlock := work.Block[l]
	if newBlock == 0 {
		return true, false
	}

	nlibs := work.NLibs[newBlock]

	// The block has escaped the ladder.
	if nlibs >= 3 {
		return true, true
	}

	// Continue ladder reading.
	if nlibs == 2 {
		return true, work.readLadderAttackStack(l, depth+1, stack, slot+1) == Pass
	}

	// The extension leaves the block in atari.
	return true, false
}

// failedLadderAttack detects an unsuccessful continuation
// of a chase against the last-played enemy group.
// p is the position before the attack, work after it.
//
// This is a heuristic: failure to prove a ladder capture
// does not necessarily mean that the attack has no value.
func (p *Position) FailedLadderAttack(work *Position, pt int) bool {
	target := p.Last

	if target == Pass || !p.Valid(target) {
		return false
	}

	enemy := Other(p.ToPlay)
	if p.Color[target] != enemy {
		return false
	}

	// Only consider attacks against two-liberty groups.
	b := p.Block[target]
	if b == 0 || p.NLibs[b] != 2 {
		return false
	}

	// The candidate move must give atari without capturing
	// the target group.
	if work.Color[target] != enemy {
		return false
	}

	b = work.Block[target]
	if b == 0 || work.NLibs[b] != 1 {
		return false
	}

	lib := work.FirstLiberty(b)
	if lib == Pass {
		return false
	}

	// Simulate the natural escape.
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)
	escape := stack.copyAt(work, 0)
	if !escape.PlayFast(lib) {
		return false
	}

	b = escape.Block[target]
	if b == 0 {
		return false
	}

	nlibs := escape.NLibs[b]

	// The group escapes from the ladder immediately.
	if nlibs >= 3 {
		return true
	}

	// The escape is itself a self-atari.
	if nlibs < 2 {
		return false
	}

	// Continue reading the ladder from the resulting position.
	return escape.readLadderAttackStack(target, 0, stack, 1) == Pass
}