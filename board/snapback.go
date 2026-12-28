package board

// isSnapback checks a position immediately after a self-atari at move.
// The opponent must legally capture that group, after which we must be
// able to immediately capture the capturing group, gaining more stones
// than we sacrificed. PlayFast maintains liberties and simple ko legality.
// This is a local tactical test, not a proof of the best continuation.
func (p *Position) IsSnapback(move int) bool {
	return p.isSnapbackStack(move, nil, 0)
}

func (p *Position) isSnapbackStack(move int, stack *tacticalPositionStack, slot int) bool {
	b := p.Block[move]
	if b == 0 || p.NLibs[b] != 1 {
		return false
	}
	capture := p.FirstLiberty(b)
	if capture == Pass {
		return false
	}
	if stack == nil {
		stack = borrowTacticalStack()
		defer tacticalStackPool.Put(stack)
	}
	work := stack.copyAt(p, slot)
	if !work.PlayFast(capture) || work.Color[move] != Empty {
		return false
	}
	lost := work.Captures[p.ToPlay&1] - p.Captures[p.ToPlay&1]
	cb := work.Block[capture]
	if cb == 0 || work.NLibs[cb] != 1 || int(work.BSize[cb]) <= lost {
		return false
	}
	pt := work.FirstLiberty(cb)
	if pt == Pass {
		return false
	}
	// The recapture must be on a stone removed from the original group.
	if p.Block[pt] != b || !work.PlayFast(pt) {
		return false
	}
	return work.Color[capture] == Empty
}

// leavesInSnapback tests whether the group at pt can be
// captured by an opposing snapback.
//
// The position is assumed to be the one after playing pt,
// with the opponent to move.
func (p *Position) LeavesInSnapback(pt int) bool {
	b := p.Block[pt]

	if b == 0 || p.NLibs[b] != 2 {
		return false
	}

	l1, l2 := p.TwoLiberties(b)
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)

	for _, lib := range [2]int{l1, l2} {
		if lib == Pass {
			continue
		}
		work := stack.copyAt(p, 0)

		if !work.PlayFast(lib) {
			continue
		}

		// The opponent's move must leave their own group
		// in atari while threatening our group.
		enemy := work.Block[lib]
		if enemy == 0 || work.NLibs[enemy] != 1 {
			continue
		}

		own := work.Block[pt]
		if own == 0 || work.NLibs[own] != 1 {
			continue
		}

		if work.isSnapbackStack(lib, stack, 1) {
			return true
		}
	}

	return false
}