package board

// BadSingleStoneSelfAtari identifies a single-stone
// sacrifice without an obvious tactical justification.
//
// p is the position before the move.
// after is the position after the move.
func (p *Position) BadSingleStoneSelfAtari(
	after *Position, move int,
) bool {
	if !p.Valid(move) || p.Color[move] != Empty {
		return false
	}

	b := after.Block[move]

	if b == 0 ||
		after.BSize[b] != 1 ||
		after.NLibs[b] != 1 {
		return false
	}

	// Do not penalize a sacrifice that has already
	// captured opposing stones.
	color := p.ToPlay

	if after.Captures[color&1] > p.Captures[color&1] {
		return false
	}

	lib := after.FirstLiberty(b)

	if lib == Pass {
		return false
	}

	// Examine what happens if the opponent
	// accepts the sacrifice.
	work := *after

	if !work.PlayFast(lib) {
		return false
	}

	// Ko creation is potentially useful.
	if work.Ko != Pass {
		return false
	}

	// The capturing block must exist.
	capturer := work.Block[lib]

	if capturer == 0 {
		return false
	}

	// Possible snapback or shortage-of-liberties tesuji.
	if work.NLibs[capturer] <= 2 {
		return false
	}

	// Did the sacrifice create an opportunity
	// to attack another nearby enemy block?
	for _, d := range Offsets {
		n := move + d

		if work.Color[n] != Other(color) {
			continue
		}

		enemyBlock := work.Block[n]

		if enemyBlock != 0 &&
			work.NLibs[enemyBlock] <= 2 {
			return false
		}
	}

	// No obvious tactical justification.
	return true
}

// SelfAtariMakesEnemyAlive detects a self-atari whose acceptance
// gives an enemy block two real single-point eyes.
//
// p is the position before the sacrifice.
// after is the position after the sacrifice.
func (p *Position) SelfAtariMakesEnemyAlive(
	after *Position, move int,
) bool {
	if !p.Valid(move) || p.Color[move] != Empty {
		return false
	}

	b := after.Block[move]

	if b == 0 || after.NLibs[b] != 1 {
		return false
	}

	// Find the opponent's capturing move.
	lib := after.FirstLiberty(b)
	if lib == Pass {
		return false
	}

	// Simulate acceptance of the sacrifice.
	work := *after

	if !work.PlayFast(lib) {
		return false
	}

	// Make sure the sacrificed block was captured.
	if work.Color[move] != Empty {
		return false
	}

	enemy := after.ToPlay
	var seen [MaxBlocks]bool

	// Examine enemy blocks bordering the vacated intersections.
	// Use the circular stone list from before the capture.
	head := after.BlockHead[b]
	pt := head

	for {
		for _, d := range Offsets {
			nb := int(pt) + d

			if work.Color[nb] != enemy {
				continue
			}

			b2 := work.Block[nb]

			if b2 == 0 || seen[b2] {
				continue
			}

			seen[b2] = true

			if work.CountSinglePointEyes(b2, 2) >= 2 {
				return true
			}
		}

		pt = after.NextStone[pt]
		if pt == head {
			break
		}
	}

	return false
}