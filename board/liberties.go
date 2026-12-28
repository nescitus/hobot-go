package board

import "math/bits"

// FirstLiberty returns the first liberty in board-index
// order, or Pass if no liberty exists. To be used on
// one liberty groups for spedup.
func (p *Position) FirstLiberty(b uint8) int {
	if b == 0 || p.NLibs[b] == 0 {
		return Pass
	}

	for wi, word := range p.Libs[b] {
		if word != 0 {
			return wi*64 + bits.TrailingZeros64(word)
		}
	}

	return Pass
}

// TwoLiberties returns the first two liberties in
// board-index order. Missing liberties are marked Pass.
func (p *Position) TwoLiberties(b uint8) (int, int) {
	if b == 0 {
		return Pass, Pass
	}

	first := Pass

	for wi, word := range p.Libs[b] {
		for word != 0 {
			pt := wi*64 + bits.TrailingZeros64(word)

			if first != Pass {
				return first, pt
			}

			first = pt
			word &= word - 1
		}
	}

	return first, Pass
}

// ThreeLiberties returns the first three liberties in
// board-index order. Missing liberties are marked Pass.
func (p *Position) ThreeLiberties(b uint8) (int, int, int) {
	if b == 0 {
		return Pass, Pass, Pass
	}

	first, second := Pass, Pass

	for wi, word := range p.Libs[b] {
		for word != 0 {
			pt := wi*64 + bits.TrailingZeros64(word)

			if first == Pass {
				first = pt
			} else if second == Pass {
				second = pt
			} else {
				return first, second, pt
			}

			word &= word - 1
		}
	}

	return first, second, Pass
}

// FourLiberties returns the first four liberties in
// board-index order. Missing liberties are marked Pass.
func (p *Position) FourLiberties(b uint8) (int, int, int, int) {
	if b == 0 {
		return Pass, Pass, Pass, Pass
	}

	first, second, third := Pass, Pass, Pass

	for wi, word := range p.Libs[b] {
		for word != 0 {
			pt := wi*64 + bits.TrailingZeros64(word)

			if first == Pass {
				first = pt
			} else if second == Pass {
				second = pt
			} else if third == Pass {
				third = pt
			} else {
				return first, second, third, pt
			}

			word &= word - 1
		}
	}

	return first, second, third, Pass
}

// groupLiberties extracts distinct liberties from the incremental bitsets.
// It returns at most limit entries, ordered by board index.
func (p *Position) GroupLiberties(b uint8, limit int) []int {
	if b == 0 || p.BSize[b] == 0 || limit <= 0 {
		return nil
	}
	result := make([]int, 0, limit)
	for wi, word := range p.Libs[b] {
		for word != 0 {
			j := bits.TrailingZeros64(word)
			result = append(result, wi*64+j)
			if len(result) == limit {
				return result
			}
			word &= word - 1
		}
	}
	return result
}