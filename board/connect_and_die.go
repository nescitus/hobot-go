package board

// ConnectAndDie detects a block in atari whose only possible
// extension connects it to another block, leaving the combined
// block immediately capturable.
//
// The endangered block must belong to the side to move.
func (p *Position) ConnectAndDie(pt int) bool {
	if !p.Valid(pt) || p.Color[pt] != p.ToPlay {
		return false
	}

	b := p.Block[pt]
	if b == 0 || p.NLibs[b] != 1 {
		return false
	}

	lib := p.FirstLiberty(b)
	if lib == Pass || !p.IsLegal(lib) {
		return false
	}

	// The extension must connect to another friendly block.
	connects := false

	for _, d := range Offsets {
		n := lib + d
		if p.Color[n] == p.ToPlay &&
			p.Block[n] != b {
			connects = true
			break
		}
	}

	if !connects {
		return false
	}

	// Conservatively reject positions with alternative
	// legal countercaptures.
	for _, enemyBlock := range p.neighborAtariBlocks(b) {
		capture := p.FirstLiberty(enemyBlock)

		if capture != Pass && capture != lib &&
			p.IsLegal(capture) {
			return false
		}
	}

	// Test the connection.
	work := *p
	if !work.PlayFast(lib) {
		return false
	}

	newBlock := work.Block[lib]
	if newBlock == 0 || work.NLibs[newBlock] != 1 {
		return false
	}

	// Confirm that the opponent can actually capture,
	// accounting for possible ko restrictions.
	capture := work.FirstLiberty(newBlock)

	return capture != Pass && work.IsLegal(capture)
}

// ConnectAndDieAttack returns an attacking move that puts
// a two-liberty enemy block into a connect-and-die situation.
// The attacker must be the side to move.
func (p *Position) ConnectAndDieAttack(pt int) int {
	if !p.Valid(pt) || p.Color[pt] != Other(p.ToPlay) {
		return Pass
	}

	b := p.Block[pt]
	if b == 0 || p.NLibs[b] != 2 {
		return Pass
	}

	l1, l2 := p.TwoLiberties(b)

	for _, move := range [2]int{l1, l2} {
		if move == Pass || !p.IsLegal(move) {
			continue
		}

		work := *p
		if !work.PlayFast(move) {
			continue
		}

		// Exclude ordinary self-atari attacks.
		attacker := work.Block[move]
		if attacker == 0 || work.NLibs[attacker] <= 1 {
			continue
		}

		if work.ConnectAndDie(pt) {
			return move
		}
	}

	return Pass
}

// ConnectAndDieThreats returns representative points of
// friendly blocks vulnerable to connect-and-die if the
// opponent were to move next.
func (p *Position) ConnectAndDieThreats() []int {
	var threats []int
	var seen [MaxBlocks]bool

	work := *p

	// Give the opponent the initiative.
	// Passing also clears any existing ko restriction.
	if !work.PlayFast(Pass) {
		return nil
	}

	p.Points(func(pt int) {
		if p.Color[pt] != p.ToPlay {
			return
		}

		b := p.Block[pt]
		if b == 0 || seen[b] {
			return
		}

		seen[b] = true

		if p.NLibs[b] != 2 {
			return
		}

		if work.ConnectAndDieAttack(pt) != Pass {
			threats = append(threats, pt)
		}
	})

	return threats
}

// DefensiveConnection returns the number of friendly stones
// saved from connect-and-die by connecting other friendly blocks.
//
// The connection must be remote in the topological sense:
// it must not directly touch the endangered block.
func (p *Position) DefensiveConnection(
	after *Position,
	move int,
	threats []int,
) int {
	if len(threats) == 0 {
		return 0
	}

	if !p.Valid(move) || p.Color[move] != Empty {
		return 0
	}

	// Identify distinct friendly blocks joined by the move.
	var joined [4]uint8
	nJoined := 0

	for _, d := range Offsets {
		nb := move + d

		if p.Color[nb] != p.ToPlay {
			continue
		}

		b := p.Block[nb]
		if b == 0 {
			continue
		}

		duplicate := false
		for i := 0; i < nJoined; i++ {
			if joined[i] == b {
				duplicate = true
				break
			}
		}

		if !duplicate {
			joined[nJoined] = b
			nJoined++
		}
	}

	// This must be an actual connection.
	if nJoined < 2 {
		return 0
	}

	// Do not reward a connection that is itself in atari.
	connected := after.Block[move]
	if connected == 0 || after.NLibs[connected] <= 1 {
		return 0
	}

	rescued := 0

	for _, pt := range threats {
		oldBlock := p.Block[pt]

		if oldBlock == 0 {
			continue
		}

		// Exclude direct connections to the endangered block.
		direct := false
		for i := 0; i < nJoined; i++ {
			if joined[i] == oldBlock {
				direct = true
				break
			}
		}

		if direct {
			continue
		}

		if after.Color[pt] != p.ToPlay {
			continue
		}

		newBlock := after.Block[pt]
		if newBlock == 0 || after.NLibs[newBlock] < 2 {
			continue
		}

		// The opponent is now actually the side to move.
		// Check whether either attacking liberty still works.
		if after.ConnectAndDieAttack(pt) != Pass {
			continue
		}

		rescued += int(p.BSize[oldBlock])
	}

	return rescued
}

// UnescapableAtari detects a block in atari that has
// no legal adjacent countercapture and whose direct
// extension leaves it immediately capturable.
//
// The defender must be the side to move.
func (p *Position) UnescapableAtari(pt int) bool {
	if !p.Valid(pt) || p.Color[pt] != p.ToPlay {
		return false
	}

	b := p.Block[pt]
	if b == 0 || p.NLibs[b] != 1 {
		return false
	}

	lib := p.FirstLiberty(b)
	if lib == Pass {
		return false
	}

	// Conservatively exclude possible countercaptures.
	for _, enemy := range p.neighborAtariBlocks(b) {
		capture := p.FirstLiberty(enemy)

		if capture != Pass && p.IsLegal(capture) {
			return false
		}
	}

	var work Position
	work.CopyTacticalFrom(p)

	if !work.PlayFast(lib) {
		return false
	}

	newBlock := work.Block[lib]

	if newBlock == 0 || work.NLibs[newBlock] != 1 {
		return false
	}

	// Verify that the attacker can legally capture,
	// taking ko restrictions into account.
	capture := work.FirstLiberty(newBlock)

	return capture != Pass && work.IsLegal(capture)
}