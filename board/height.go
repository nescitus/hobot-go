package board

// prior for occupying empty neighbourhood,scaled by line height
const priorEmptyArea = 10.0

func (p *Position) lineHeight(pt int) int {
	row := pt/W - (N - p.Size)
	col := pt % W
	if row > p.Size/2 {
		row = p.Size + 1 - row
	}
	if col > p.Size/2 {
		col = p.Size + 1 - col
	}
	if row < col {
		return row - 1
	}
	return col - 1
}

// emptyArea reports that no stones occur within Manhattan distance dist
// of pt. Off-board points are ignored (as in Michi's empty_area()).
// pt must be a valid board intersection.
func (p *Position) emptyArea(pt, dist int) bool {
	row := pt/W - (N - p.Size)
	col := pt % W
	for dr := -dist; dr <= dist; dr++ {
		r := row + dr
		if r < 1 || r > p.Size {
			continue
		}
		width := dist - AbsInt(dr)
		for dc := -width; dc <= width; dc++ {
			c := col + dc
			if c < 1 || c > p.Size {
				continue
			}
			color := p.Color[(r+N-p.Size)*W+c]
			if color == Black || color == White {
				return false
			}
		}
	}
	return true
}

func AbsInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// EmptyAreaHeightPrior returns virtual visits and wins to add to a move.
// First/second line: 10 virtual losses; optional fifth-line penalty (except 9x9).
// Third line: 10 virtual wins.
// Fourth line: 5 virtual wins.
// Only applies when no stones are within Manhattan distance 3.
func (p *Position) EmptyAreaHeightPrior(pt int) (visits, wins float64) {
	if !p.Valid(pt) || p.Color[pt] != Empty {
		return 0, 0
	}

	height := p.lineHeight(pt)
	if height > 4 || (height == 4 && ( p.Size == 9)) || !p.emptyArea(pt, 3) {
		return 0, 0
	}

	switch height {
	case 0, 1, 4:
		return priorEmptyArea, 0
	case 2:
		return priorEmptyArea, priorEmptyArea
	case 3:
		return priorEmptyArea / 2, priorEmptyArea / 2
	}

	return 0, 0
}

// Moves that are too high/too low should not be played
// in isolation form other stones.
func (p *Position) RejectByHeight(pt int) bool {

	height := p.lineHeight(pt)

	if height < 2 && p.emptyArea(pt, 5) {
		return true
	}

	if height > 4 && p.emptyArea(pt, 5) {
		return true
	}

	return false
}
