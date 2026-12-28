package board

// TacticalResult describes attacks/defences of the group containing pt.
// Moves and Sizes have matching indices. InAtari reports whether the group
// presently has exactly one liberty; a two-liberty ladder threat is reported
// via Moves but does not set InAtari (matching Hobot-C).
type TacticalResult struct {
	InAtari bool
	Moves   []int
	Sizes   []int
}

// neighborAtariBlocks returns distinct enemy block IDs sharing an edge with b
// and having exactly one liberty.
func (p *Position) neighborAtariBlocks(b uint8) []uint8 {
	if b == 0 || p.BSize[b] == 0 {
		return nil
	}

	var seen [MaxBlocks]bool
	var blocks []uint8

	head := p.BlockHead[b]
	pt := head
	color := p.Color[head]

	for {
		for _, d := range Offsets {
			n := int(pt) + d
			if n < 0 || n >= BoardSize {
				continue
			}

			b1 := p.Block[n]
			if b1 != 0 && b1 != b && !seen[b1] &&
				p.Color[n] != color && p.NLibs[b1] == 1 {
				seen[b1] = true
				blocks = append(blocks, b1)
			}
		}

		pt = p.NextStone[pt]
		if pt == head {
			break
		}
	}

	return blocks
}

func (p *Position) EmptyNeighborCount(pt int) int {
	count := 0
	for _, d := range Offsets {
		if p.Color[pt+d] == Empty {
			count++
		}
	}
	return count
}

func appendUnique(s []int, m int) []int {
	for _, v := range s {
		if v == m {
			return s
		}
	}
	return append(s, m)
}

// FixAtari mirrors the C fix_atari interface, without modifying the Position.
// singleptOK=true matches SINGLEPT_OK in the original: one-stone groups are
// ignored. twoLibEdgeOnly skips expensive reading unless both liberties lie
// on the first line, as in the C code.
func (p *Position) FixAtari(pt int, singleptOK, twoLibTest, twoLibEdgeOnly bool) TacticalResult {
	return p.fixAtariStack(pt, singleptOK, twoLibTest, twoLibEdgeOnly, nil, 0)
}

func (p *Position) fixAtariStack(pt int, singleptOK, twoLibTest, twoLibEdgeOnly bool, stack *tacticalPositionStack, slot int) TacticalResult {
	var result TacticalResult

	if !p.Valid(pt) || p.Block[pt] == 0 {
		return result
	}

	b := p.Block[pt]
	size := int(p.BSize[b])

	if singleptOK && size == 1 {
		return result
	}

	nlibs := int(p.NLibs[b])

	if nlibs >= 2 {
		if twoLibTest && nlibs == 2 && size > 1 {
			l1, l2 := p.TwoLiberties(b)

			if l2 != Pass && (!twoLibEdgeOnly ||
				(p.lineHeight(l1) == 0 && p.lineHeight(l2) == 0)) {

				// The ladder reader does not modify p.
				if stack == nil {
					stack = borrowTacticalStack()
					defer tacticalStackPool.Put(stack)
				}
				if move := p.readLadderAttackStack(pt, 0, stack, slot); move != Pass {
					result.Moves = []int{move}
					result.Sizes = []int{size}
				}
			}
		}
		return result
	}

	if nlibs != 1 {
		return result
	}

	result.InAtari = true
	l := p.FirstLiberty(b)

	if l == Pass {
		return result
	}

	// Capture an opponent's block.
	if p.Color[pt] == Other(p.ToPlay) {
		if p.IsLegal(l) {
			result.Moves = []int{l}
			result.Sizes = []int{size}
		}
		return result
	}

	// Defend our block by countercapturing an adjacent opponent block.
	// Remember whether an alternative to the direct extension exists.
	hasAlternative := false

	for _, enemyBlock := range p.neighborAtariBlocks(b) {
		enemySize := int(p.BSize[enemyBlock])
		at := p.FirstLiberty(enemyBlock)

		if at != Pass && p.IsLegal(at) {
			if at != l {
				hasAlternative = true
			}

			oldLen := len(result.Moves)
			result.Moves = appendUnique(result.Moves, at)

			if len(result.Moves) != oldLen {
				result.Sizes = append(result.Sizes, enemySize)
			}
		}
	}

	// Keep corresponding sizes together while sorting.
	for i := 0; i < len(result.Moves); i++ {
		for j := i + 1; j < len(result.Moves); j++ {
			if result.Moves[j] < result.Moves[i] {
				result.Moves[i], result.Moves[j] =
					result.Moves[j], result.Moves[i]

				result.Sizes[i], result.Sizes[j] =
					result.Sizes[j], result.Sizes[i]
			}
		}
	}

	// Test the direct extension only once.
	if stack == nil {
		stack = borrowTacticalStack()
		defer tacticalStackPool.Put(stack)
	}
	work := stack.copyAt(p, slot)
	if !work.PlayFast(l) {
		return result
	}

	newBlock := work.Block[l]
	if newBlock == 0 {
		return result
	}

	newLibs := int(work.NLibs[newBlock])

	// Integrated connect-and-die detection.
	// Reuse the simulated extension and the countercapture list.
	if newLibs == 1 && !hasAlternative {
		connects := false

		for _, d := range Offsets {
			nb := l + d
			if p.Color[nb] == p.ToPlay &&
				p.Block[nb] != b {
				connects = true
				break
			}
		}

		if connects {
			capture := work.FirstLiberty(newBlock)

			if capture != Pass && work.IsLegal(capture) {
				// The connection leaves the combined block
				// immediately capturable. Even if the extension
				// was proposed as a countercapture, reject it.
				result.Moves = nil
				result.Sizes = nil
				return result
			}
		}
	}

	add := newLibs >= 3 ||
		(newLibs >= 2 && len(result.Moves) > 0)

	if !add && newLibs == 2 {
		add = work.readLadderAttackStack(l, 0, stack, slot+1) == Pass
	}

	if add {
		oldLen := len(result.Moves)
		result.Moves = appendUnique(result.Moves, l)

		if len(result.Moves) != oldLen {
			result.Sizes = append(
				result.Sizes, int(work.BSize[newBlock]))
		}
	}

	return result
}
