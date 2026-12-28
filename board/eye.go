package board

func (p *Position) Eyeish(pt int) uint8 {
	if !p.Valid(pt) || p.Color[pt] != Empty {
		return Empty
	}
	var c uint8
	for _, d := range Offsets {
		v := p.Color[pt+d]
		if v == Out {
			continue
		}
		if v == Empty {
			return Empty
		}
		if c == Empty {
			c = v
		} else if v != c {
			return Empty
		}
	}
	return c
}

func (p *Position) Eye(pt int) uint8 {
	c := p.Eyeish(pt)
	if c == Empty {
		return Empty
	}
	falseCount := 0
	atEdge := false
	for _, d := range diagonals {
		v := p.Color[pt+d]
		if v == Out {
			atEdge = true
		} else if v == Other(c) {
			falseCount++
		}
	}
	if atEdge {
		falseCount++
	}
	if falseCount >= 2 {
		return Empty
	}
	return c
}

// CountSinglePointEyes counts distinct real one-point
// eyes belonging entirely to the specified block.
// Stops as soon as limit eyes have been found.
func (p *Position) CountSinglePointEyes(b uint8, limit int) int {
	if b == 0 || p.BSize[b] == 0 || limit <= 0 {
		return 0
	}

	color := p.Color[p.BlockHead[b]]
	count := 0

	for _, lib := range p.GroupLiberties(b, 0) {
		if p.Eye(lib) != color {
			continue
		}

		// All surrounding stones must belong to this block.
		// Do not count eyes shared with separate blocks.
		ownEye := true

		for _, d := range Offsets {
			nb := lib + d

			if p.Color[nb] == Out {
				continue
			}

			if p.Block[nb] != b {
				ownEye = false
				break
			}
		}

		if ownEye {
			count++

			if count >= limit {
				return count
			}
		}
	}

	return count
}
