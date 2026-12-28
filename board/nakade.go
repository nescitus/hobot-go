package board

const nakadeMaxArea = 6

// nakadeArea gathers the entire orthogonally connected empty region containing
// around. As in Pachi, it is accepted only if it contains at most six points
// and touches no stones of the color opposite surroundingColor. The board edge
// may form part of the boundary. The returned array is not a liberty list.
func (p *Position) NakadeArea(around int, surroundingColor uint8) ([nakadeMaxArea]int, int) {
	var area [nakadeMaxArea]int
	if !p.Valid(around) || p.Color[around] != Empty ||
		(surroundingColor != Black && surroundingColor != White) {
		return area, 0
	}

	area[0] = around
	n := 1
	for i := 0; i < n; i++ {
		for _, d := range Offsets {
			pt := area[i] + d
			if pt < 0 || pt >= BoardSize {
				continue
			}
			switch p.Color[pt] {
			case Other(surroundingColor):
				return area, 0
			case Empty:
				found := false
				for j := 0; j < n; j++ {
					if area[j] == pt {
						found = true
						break
					}
				}
				if !found {
					if n == nakadeMaxArea {
						return area, 0
					}
					area[n] = pt
					n++
				}
			}
		}
	}
	return area, n
}

// nakadeShapePoint is the degree-histogram classifier from Pachi's nakade.c.
// A Pass result means there is no unique recognized vital point.
func NakadeShapePoint(area [nakadeMaxArea]int, n int) int {
	if n < 3 || n > nakadeMaxArea {
		return Pass
	}
	var histogram [5]int
	var pointByDegree [5]int
	for i := 0; i < n; i++ {
		degree := 0
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			d := area[j] - area[i]
			if d == -W || d == W || d == -1 || d == 1 {
				degree++
			}
		}
		histogram[degree]++
		pointByDegree[degree] = area[i]
	}
	switch n {
	case 3:
		if histogram[2] == 1 { // straight or bent three
			return pointByDegree[2]
		}
	case 4:
		if histogram[3] == 1 { // T / tetris four
			return pointByDegree[3]
		}
	case 5:
		if histogram[3] == 1 && histogram[1] == 1 { // bulky five
			return pointByDegree[3]
		}
		if histogram[4] == 1 { // cross five
			return pointByDegree[4]
		}
	case 6:
		if histogram[4] == 1 && histogram[2] == 3 { // rabbity six
			return pointByDegree[4]
		}
	}
	return Pass
}

// NakadePoint returns Pachi's vital point in an enclosed empty region, or Pass.
// It does not prove that the surrounding group is alive, or that the move is
// legal; callers must verify legality and safety separately.
func (p *Position) NakadePoint(around int, surroundingColor uint8) int {
	area, n := p.NakadeArea(around, surroundingColor)
	return NakadeShapePoint(area, n)
}

// NakadeDeadShape recognizes Pachi's catalog of small dead eye-space shapes.
// It is shape classification, not full life-and-death reading.
func (p *Position) NakadeDeadShape(around int, surroundingColor uint8) bool {
	area, n := p.NakadeArea(around, surroundingColor)
	if n == 0 {
		return false
	}
	if n <= 3 {
		return true
	}
	if n == 4 {
		var degree2 int
		for i := 0; i < n; i++ {
			degree := 0
			for j := 0; j < n; j++ {
				if i != j {
					d := area[j] - area[i]
					if d == -W || d == W || d == -1 || d == 1 {
						degree++
					}
				}
			}
			if degree == 2 {
				degree2++
			}
		}
		if degree2 == 4 { // square four has no unique vital point
			return true
		}
	}
	return NakadeShapePoint(area, n) != Pass
}
