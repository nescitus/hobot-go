package board

// CountNewAtaris counts distinct enemy groups reduced from two liberties
// to one. The resulting position matters: captures can add liberties.
func (p *Position) CountNewAtaris(after *Position, move int) int {
	var seen [MaxBlocks]bool
	count := 0
	for _, d := range Offsets {
		pt := move + d
		if p.Color[pt] != Other(p.ToPlay) || after.Color[pt] != p.Color[pt] {
			continue
		}
		b, next := p.Block[pt], after.Block[pt]
		if b != 0 && next != 0 && !seen[b] && p.NLibs[b] == 2 && after.NLibs[next] == 1 {
			seen[b] = true
			count++
		}
	}
	return count
}

// CreatesCompoundThreat detects a move that reduces an enemy
// group from three liberties to two. The caller must separately
// establish that the move also gives atari to another group.
func (p *Position) CreatesCompoundThreat(work *Position, pt int) bool {
	enemy := Other(p.ToPlay)

	for _, d := range Offsets {
		v := pt + d

		if p.Color[v] != enemy || work.Color[v] != enemy {
			continue
		}

		old := p.Block[v]
		b := work.Block[v]

		if old != 0 && b != 0 &&
			p.NLibs[old] == 3 && work.NLibs[b] == 2 {
			return true
		}
	}

	return false
}

func (p *Position) CreatesEdgeTwoLibThreat(
	after *Position, move int,
) bool {
	enemy := Other(p.ToPlay)
	var seen [MaxBlocks]bool

	for _, d := range Offsets {
		pt := move + d

		if p.Color[pt] != enemy {
			continue
		}

		b := p.Block[pt]
		if b == 0 || seen[b] {
			continue
		}
		seen[b] = true

		// The move must reduce a group from 3 to 2 liberties.
		if p.NLibs[b] != 3 {
			continue
		}

		// The group must still exist after the move.
		b2 := after.Block[pt]
		if b2 == 0 || after.NLibs[b2] != 2 {
			continue
		}

		l1, l2 := after.TwoLiberties(b2)
		if l2 == Pass {
			continue
		}

		// Both remaining liberties must be on the first line.
		if after.lineHeight(l1) == 0 &&
			after.lineHeight(l2) == 0 {
			return true
		}
	}

	return false
}

// VulnerableSingleStone tests whether a single stone with two
// liberties can be attacked without a viable local defense.
//
// The opponent of the stone must be the side to move.
// The original position is not modified.
func (p *Position) VulnerableSingleStone(pt int) bool {
	if !p.Valid(pt) {
		return false
	}

	b := p.Block[pt]

	if b == 0 ||
		p.BSize[b] != 1 ||
		p.NLibs[b] != 2 ||
		p.Color[pt] != Other(p.ToPlay) {
		return false
	}

	l1, l2 := p.TwoLiberties(b)
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)

	for _, attack := range [2]int{l1, l2} {
		if attack == Pass || !p.IsLegal(attack) {
			continue
		}

		work := stack.copyAt(p, 0)
		if !work.PlayFast(attack) {
			continue
		}

		// Do not consider self-atari attacks.
		attacker := work.Block[attack]
		if attacker == 0 || work.NLibs[attacker] < 2 {
			continue
		}

		// Verify that the target is actually in atari.
		target := work.Block[pt]
		if target == 0 || work.NLibs[target] != 1 {
			continue
		}

		// The defender is now to move.
		result := work.fixAtariStack(pt, false, true, false, stack, 1)

		if result.InAtari && len(result.Moves) == 0 {
			return true
		}
	}

	return false
}
