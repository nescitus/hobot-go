package board

import (
	"fmt"
	"strings"
)

// pat29src is a small, unweighted dictionary of urgent playout patterns.
// Patterns are written visually, with the candidate at the center.
//
//	X = friendly stone (relative to ToPlay)
//	O = enemy stone
//	. = empty intersection
//	# = outside the board
//	? = any state, including outside the board
//
// The seven rows must contain 1, 5, 5, 7, 5, 5, 1 symbols.
// The central symbol must be '.', and all eight symmetries
// are generated automatically. No color-swapped copies are needed.
var pat29src = []string{
	// Example: connecting two stones underneath an enemy peep.
	// Illustrative shape for testing the dictionary, not tuned knowledge.

// wedge in
	`
   ?
 ?????
 ?OXO?
???.???
 ?????
 ?????
   #
`,

// cut through thin hane
	`
   ?
 ?????
 XXO??
??O.X??
 ??.??
 ?????
   ?
`,

// countercut if opponent is thin

	`
   ?
 ??.??
 XXO.?
?.O..??
 ?..??
 ?????
   ?
`,

// basic net
`
  ?
 ?XX??
 XO.??
?X...??
 ??.??
 ?????
   ?
`,

// Hane at the head of two stones.
`
   ?
 ?????
 XX..?
?OO..??
 ?...?
 ?????
   ?
`,

// Stretch from kosumi-tsuke, third line.
`
   ?
 ?????
 ?...?
?O...??
 ?OX.?
 ??.??
   #
`,

// Stretch from kosumi-tsuke, second line.
`
   ?
 ?????
 ?...?
?O...??
 ?OX.?
 #####
   #
`,

// Block angle play with diagonal support.
`
   ?
 ?O.??
 ?.O.?
??X..??
 ?...?
 ?????
   ?
`,

// Block angle play with knight's move support.
`
   ?
 O..??
 ?.O.?
??X..??
 ?...?
 ?????
   ?
`,

// Block a supported thrust.
`
   ?
 ?????
 ?...?
??...??
 ?XOX?
 ??O??
   ?
`,

// Stretch against a supported bump.
`
   ?
 ?????
 ?...?
??...??
 OOX.?
 ?????
   ?
`,

//extend, preventing hane

	`
   ?
 ?????
 OO..?
??X..??
 ?...?
 ?????
   ?
`,

// magari if opponent does not react to previous pattern
	`
   ?
 ?????
 ?...?
?OO..??
 ?XX.?
 ?????
   ?
`,

// Extend from a crosscut.
`
   ?
 ?????
 ??..?
?OX..??
 XO..?
 ?..??
   ?
`,

// Protect against a potential cut.
`
   ?
 ??OO?
 ?.XOX
??..X.?
 ??...
 ?????
   ?
`,

// Second-line block.
`
   ?
 ?????
 .OX??
..O...?
 .....
 #####
   #
`,

// First-line block.
`
   ?
 ?????
 .OX??
..O...?
 #####
 #####
   #
`,

}

const pat29Size = 29

// Two bits per intersection: 00 empty, 01 friendly,
// 10 enemy, 11 off-board. The wildcard masks out both bits.
type pat29Pattern struct {
	mask  uint64
	value uint64
}

type pat29Offset struct {
	row, col int
}

var (
	pat29Patterns []pat29Pattern

	// Only intersections constrained by at least one compiled pattern
	// are read during matching. The center is checked separately.
	pat29Samples []int

	// Index zero is a sentinel for points outside the active board.
	// These tables are immutable after init, including during parallel
	// playouts. They also support boards smaller than 19x19.
	pat29Points [N + 1][BoardSize][pat29Size]uint16
)

func init() {
	widths := [...]int{1, 5, 5, 7, 5, 5, 1}
	var offsets [pat29Size]pat29Offset
	var indices [7][7]int

	k := 0
	for r, width := range widths {
		half := width / 2
		for c := -half; c <= half; c++ {
			offsets[k] = pat29Offset{row: r - 3, col: c}
			indices[r][c+3] = k
			k++
		}
	}

	// Translate each visual pattern into its eight packed symmetries.
	seen := make(map[pat29Pattern]bool)
	var used uint64
	for id, source := range pat29src {
		rows := strings.Fields(source)
		if len(rows) != len(widths) {
			panic(fmt.Sprintf("pat29 %d: expected seven rows", id+1))
		}

		var symbols [pat29Size]byte
		k := 0
		for r, width := range widths {
			if len(rows[r]) != width {
				panic(fmt.Sprintf("pat29 %d: row %d must have %d symbols",
					id+1, r+1, width))
			}
			for c := 0; c < width; c++ {
				symbols[k] = rows[r][c]
				k++
			}
		}

		const center = pat29Size / 2
		if symbols[center] != '.' {
			panic(fmt.Sprintf("pat29 %d: center must be empty (.)", id+1))
		}

		for sym := 0; sym < 8; sym++ {
			var pattern pat29Pattern

			for i, symbol := range symbols {
				var value uint64
				switch symbol {
				case '?':
					continue
				case '.':
					value = 0
				case 'X':
					value = 1
				case 'O':
					value = 2
				case '#':
					value = 3
				default:
					panic(fmt.Sprintf("pat29 %d: invalid symbol %q",
						id+1, symbol))
				}

				// The empty center is checked by Pat29 itself.
				if i == center {
					continue
				}

				r, c := offsets[i].row, offsets[i].col
				if sym&4 != 0 {
					r, c = c, r
				}
				if sym&1 != 0 {
					r = -r
				}
				if sym&2 != 0 {
					c = -c
				}

				shift := uint(2 * indices[r+3][c+3])
				pattern.mask |= uint64(3) << shift
				pattern.value |= value << shift
			}

			if pattern.mask == 0 {
				panic(fmt.Sprintf("pat29 %d: no constraints outside center",
					id+1))
			}

			// Symmetric shapes need fewer than eight compiled copies.
			if !seen[pattern] {
				seen[pattern] = true
				pat29Patterns = append(pat29Patterns, pattern)
				used |= pattern.mask
			}
		}
	}

	for i := 0; i < pat29Size; i++ {
		if used&(uint64(3)<<uint(2*i)) != 0 {
			pat29Samples = append(pat29Samples, i)
		}
	}

	// Precompute active-board coordinates, avoiding row wrapping and
	// bounds tests in the playout matcher.
	for size := 2; size <= N; size++ {
		top := N - size + 1
		for r := top; r <= N; r++ {
			for c := 1; c <= size; c++ {
				pt := r*W + c

				for _, i := range pat29Samples {
					nr := r + offsets[i].row
					nc := c + offsets[i].col
					if nr >= top && nr <= N && nc >= 1 && nc <= size {
						pat29Points[size][pt][i] = uint16(nr*W + nc)
					}
				}
			}
		}
	}
}

// Pat29 reports whether an empty intersection matches any urgent
// pattern for the side to move. Legality and tactical acceptance
// are the responsibility of the calling move generator.
func (p *Position) Pat29(pt int) bool {
	if len(pat29Patterns) == 0 || !p.Valid(pt) || p.Color[pt] != Empty {
		return false
	}

	points := &pat29Points[p.Size][pt]
	var code uint64

	for _, i := range pat29Samples {
		index := points[i]
		var value uint64
		if index == 0 {
			value = 3
		} else {
			switch p.Color[index] {
			case Empty:
				value = 0
			case Out:
				value = 3
			case p.ToPlay:
				value = 1
			default:
				value = 2
			}
		}

		code |= value << uint(2*i)
	}

	for _, pattern := range pat29Patterns {
		if code & pattern.mask == pattern.value {
			return true
		}
	}
	return false
}
