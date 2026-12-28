package board

const (
	maxSacrificeDepth = 8
	maxSacrificeNodes = 128
)

// IsKillingSacrifice recognizes a restricted class of two- and three-stone
// self-atari attacks. It proves capture within the local reading model, not
// unconditional life and death. Ko, escape, and exhausted budgets fail closed.
func (p *Position) IsKillingSacrifice(pt int) bool {
	if !p.IsLegal(pt) {
		return false
	}
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)
	work := stack.copyAt(p, 0)
	if !work.PlayFast(pt) {
		return false
	}
	return p.killingSacrificeAfterStack(work, pt, stack, 1)
}

// KillingSacrificeAfter reuses an already simulated candidate. p is the
// original position; after is the position immediately after playing pt.
func (p *Position) KillingSacrificeAfter(after *Position, pt int) bool {
	return p.killingSacrificeAfterStack(after, pt, nil, 0)
}

// Keep the same stack across all target blocks. When the caller
// already simulated the initial sacrifice on the stack, start in
// the following slot so that both input positions remain intact.
func (p *Position) killingSacrificeAfterStack(after *Position, pt int, stack *tacticalPositionStack, slot int) bool {
	if !p.Valid(pt) || p.Color[pt] != Empty || after.Color[pt] != p.ToPlay || after.Ko != Pass {
		return false
	}
	b := after.Block[pt]
	if b == 0 || after.NLibs[b] != 1 || after.BSize[b] < 2 || after.BSize[b] > 3 {
		return false
	}
	// The initial sacrifice must give a new atari. No generic self-atari
	// exemption, and no search for unrelated targets elsewhere on the board.
	var seen [MaxBlocks]bool
	budget := maxSacrificeNodes
	for _, d := range Offsets {
		target := pt + d
		old, id := p.Block[target], after.Block[target]
		if after.Color[target] != after.ToPlay || id == 0 || seen[id] || old == 0 ||
			p.NLibs[old] != 2 || after.NLibs[id] != 1 {
			continue
		}
		seen[id] = true
		// Avoid borrowing a stack for candidates rejected by the
		// initial sacrifice and atari tests.
		if stack == nil {
			stack = borrowTacticalStack()
			defer tacticalStackPool.Put(stack)
		}
		if sacrificeReadStack(after, target, p.ToPlay, maxSacrificeDepth, &budget, stack, slot) {
			return true
		}
	}
	return false
}

// sacrificeRead is an AND/OR local capture search. The attacker plays target
// liberties; the defender may extend, countercapture an adjacent block, or
// play elsewhere (represented by pass). A target with >3 liberties is treated
// as escaped. A single stone continuation is allowed after the initial attack.
func sacrificeRead(p *Position, target int, attacker uint8, depth int, budget *int) bool {
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)
	return sacrificeReadStack(p, target, attacker, depth, budget, stack, 0)
}

// Each search level writes into a separate slot. Sibling moves
// overwrite that slot from the unchanged parent position.
func sacrificeReadStack(p *Position, target int, attacker uint8, depth int, budget *int, stack *tacticalPositionStack, slot int) bool {
	if p.Color[target] != Other(attacker) {
		return true
	}
	if depth == 0 || *budget <= 0 || p.Ko != Pass {
		return false
	}
	*budget = *budget - 1
	b := p.Block[target]
	if b == 0 || p.NLibs[b] == 0 || p.NLibs[b] > 3 {
		return false
	}
	libs := p.GroupLiberties(b, 3)
	if p.ToPlay == attacker {
		for _, move := range libs {
			work := stack.copyAt(p, slot)
			if !work.PlayFast(move) || work.Ko != Pass {
				continue
			}
			if work.Color[target] != Other(attacker) {
				return true
			}
			own := work.Block[move]
			if work.NLibs[own] == 1 && work.BSize[own] > 3 {
				continue
			}
			if sacrificeReadStack(work, target, attacker, depth-1, budget, stack, slot+1) {
				return true
			}
		}
		return false
	}

	// All local defensive moves must fail. Countercaptures are NOT treated
	// as automatic escapes: read the position after the capture.
	moves := libs
	for _, enemy := range p.neighborAtariBlocks(b) {
		moves = appendUnique(moves, p.FirstLiberty(enemy))
	}
	moves = appendUnique(moves, Pass)
	for _, move := range moves {
		work := stack.copyAt(p, slot)
		if !work.PlayFast(move) {
			continue
		}
		if work.Ko != Pass || !sacrificeReadStack(work, target, attacker, depth-1, budget, stack, slot+1) {
			return false
		}
	}
	return true
}
