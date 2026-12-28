package board

// stabilizedStones counts stones belonging to vulnerable groups
// connected by pt to a group with substantially more liberties.
func (p *Position) StabilizedStones(work *Position, pt int) int {
	b := work.Block[pt]
	if b == 0 || work.NLibs[b] < 4 {
		return 0
	}

	var seen [4]uint8
	nSeen := 0
	strong := false
	saved := 0

	for _, d := range Offsets {
		v := pt + d

		if p.Color[v] != p.ToPlay {
			continue
		}

		old := p.Block[v]
		if old == 0 {
			continue
		}

		duplicate := false
		for i := 0; i < nSeen; i++ {
			if seen[i] == old {
				duplicate = true
				break
			}
		}

		if duplicate {
			continue
		}

		seen[nSeen] = old
		nSeen++

		libs := p.NLibs[old]

		if libs >= 4 {
			strong = true
		}

		if libs == 2 || libs == 3 {
			saved += int(p.BSize[old])
		}
	}

	if !strong {
		return 0
	}

	return saved
}

// CaptureUrgent estimates whether the opponent could escape by playing the
// capture point or countercapturing nearby. A false result is a soft prior,
// never a claim that the captured stones are unconditionally dead.
func (p *Position) CaptureUrgent(move int) bool {
	if p.Ko != Pass { // don't discount captures during a ko fight
		return true
	}
	stack := borrowTacticalStack()
	defer tacticalStackPool.Put(stack)
	defense := stack.copyAt(p, 0)
	defense.ToPlay = Other(p.ToPlay)
	// Look for alternative countercaptures of the threatened groups.
	var seen [MaxBlocks]bool
	for _, d := range Offsets {
		pt := move + d
		b := p.Block[pt]
		if b == 0 || seen[b] || p.Color[pt] != defense.ToPlay || p.NLibs[b] != 1 {
			continue
		}
		seen[b] = true
		for _, enemy := range p.neighborAtariBlocks(b) {
			lib := p.FirstLiberty(enemy)
			if lib != Pass && lib != move && defense.IsLegal(lib) {
				return true
			}
		}
	}
	if !defense.PlayFast(move) {
		return false
	}
	b := defense.Block[move]
	switch defense.NLibs[b] {
	case 1:
		lib := defense.FirstLiberty(b)
		return lib == Pass || !defense.IsLegal(lib)
	case 2:
		return defense.readLadderAttackStack(move, 0, stack, 1) == Pass
	default:
		return true
	}
}

// relievedAtariStones counts distinct pre-move friendly groups that were
// in atari and now have at least two liberties. Includes non-adjacent groups
// rescued by removal of captured stones. Two liberties are not proof of life.
func (p *Position) RelievedAtariStones(after *Position) int {
	var seen [MaxBlocks]bool
	saved := 0
	p.Points(func(pt int) {
		b := p.Block[pt]
		if b == 0 || seen[b] || p.Color[pt] != p.ToPlay || p.NLibs[b] != 1 {
			return
		}
		seen[b] = true
		if after.Color[pt] == p.ToPlay && after.NLibs[after.Block[pt]] >= 2 {
			saved += int(p.BSize[b])
		}
	})
	return saved
}
