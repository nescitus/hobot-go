package board

// IsLegal accepts or rejects a move.
func (p *Position) IsLegal(pt int) bool {

	// Easy move legality failures: invalid location, non-empty point, ko
	if !p.Valid(pt) || p.Color[pt] != Empty || pt == p.Ko {
		return false
	}

	// Fast test: we have an empty neighbouring intersection,
	// so a move is legal.
	for _, d := range Offsets {
		v := pt + d
		if p.Color[v] == Empty {
			return true
		}
	}

	// No empty neihbours. The move can still be legal if it
	// connects to own living group or kills opponent's stones.
	for _, d := range Offsets {
		v := pt + d
		id := p.Block[v]
		if id == 0 {
			continue
		}

		// The move joins a friendly block with at least two liberties
		// (one of which will be consumed by the move),
		// so the resulting block cannot be in immediate suicide.
		if p.Color[v] == p.ToPlay && p.NLibs[id] > 1 {
			return true
		}

		// This move kills enemy stone - legal.
		if p.Color[v] == Other(p.ToPlay) && p.NLibs[id] == 1 {
			return true
		}
	}

	// No legality conditions met. Illegal.
	return false
}

// There are two scenarios for making a move: full board update
// in tree search and playouts and partial board update during
// tactical analysis.

func (p *Position) Play(pt int) bool {
	return p.play(pt, false)
}

// PlayFast plays a legal move without updating the cached
// 3x3 environments. Intended for temporary positions used
// in tactical reading.
//
// Do not call Pat3 on a position modified by PlayFast.
func (p *Position) PlayFast(pt int) bool {
	return p.play(pt, true)
}

func (p *Position) play(pt int, isFast bool) bool {
	// Pass is always legal and does not update the board.
	if pt == Pass {
		p.Pass()
		return true
	}

	// Don't execute an illegal move.
	if !p.IsLegal(pt) {
		return false
	}

	player := p.ToPlay
	enemy := Other(player)
	koOld := p.Ko // will be needed only if we introduce move unmake for tactical playouts
	p.Ko = 0

	// Data about allied and enemy blocks touching the stone.
	// Will be used for recalculating liberties, killing and connecting.
	var enemyBlocks [4]uint8
	enemyBlocksCnt := 0
	var allyBlocks [4]uint8
	allyBlocksCnt := 0
	
	// Map ally and enemy blocks.
	for _, d := range Offsets {
		v := pt + d
		id := p.Block[v]
		if id == 0 {
			continue
		}
		if p.Color[v] == enemy {
			unique := true
			for j := 0; j < enemyBlocksCnt; j++ {
				if enemyBlocks[j] == id {
					unique = false
				}
			}
			if unique {
				enemyBlocks[enemyBlocksCnt] = id
				enemyBlocksCnt++
			}
		}
		if p.Color[v] == player {
			unique := true
			for j := 0; j < allyBlocksCnt; j++ {
				if allyBlocks[j] == id {
					unique = false
				}
			}
			if unique {
				allyBlocks[allyBlocksCnt] = id
				allyBlocksCnt++
			}
		}
	}

	// Remove liberties of enemy blocks.
	for j := 0; j < enemyBlocksCnt; j++ {
		p.removeLib(enemyBlocks[j], pt)
	}

	// Process capture.
	totalCaptured, singleCaptured := 0, 0

	for j := 0; j < enemyBlocksCnt; j++ {
		id := enemyBlocks[j]
		if p.BSize[id] != 0 && p.NLibs[id] == 0 {
			cnt, single := p.captureBlock(id, isFast)
			totalCaptured += cnt
			singleCaptured = single
		}
	}

	// fast version is used in tactical playouts,
	// which aren't interested in setting 3x3 patterns,
	// so we don't need to call setColor()
	if isFast {
		p.Color[pt] = player
	} else {
		p.setColor(pt, player)
	}

	// Set liberties of the own block (either initialize a new block
	// or update if we are connecting to existing block)
	var id uint8
	if allyBlocksCnt == 0 {
		id = p.newBlock()
		p.BSize[id] = 1
		p.Block[pt] = id
		p.BlockHead[id] = uint16(pt)
		p.NextStone[pt] = uint16(pt)
	} else {
		id = allyBlocks[0]
		for j := 1; j < allyBlocksCnt; j++ {
			p.mergeBlocks(id, allyBlocks[j])
		}
		p.Block[pt] = id
		head := p.BlockHead[id]
		p.NextStone[pt] = p.NextStone[head]
		p.NextStone[head] = uint16(pt)
		p.BSize[id]++
		p.removeLib(id, pt)
	}

	// Add liberties to a block where the stone belongs.
	for _, d := range Offsets {
		v := pt + d
		if p.Color[v] == Empty {
			p.addLib(id, v)
		}
	}

	// Simple ko: capture exactly one stone using a one-stone group with one liberty.
	if totalCaptured == 1 && 
	    p.BSize[id] == 1 && 
		p.NLibs[id] == 1 {
		p.Ko = singleCaptured
	}

	// Increase move and capture counters.
	p.Captures[player&1] += totalCaptured
	p.Moves++

	// Refresh last move data, side to move and ko status.
	p.Last4, p.Last3, p.Last2, p.Last = p.Last3, p.Last2, p.Last, pt
	p.ToPlay = enemy
	_ = koOld

	// Done
	return true
}

func (p *Position) Pass() {
	p.Ko = 0
	p.Moves++
	p.Last4, p.Last3, p.Last2, p.Last = p.Last3, p.Last2, p.Last, Pass
	p.ToPlay = Other(p.ToPlay)
}