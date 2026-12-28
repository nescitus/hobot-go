package main

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strings"

	. "hobot-go/board"
)

// A node in the opening-book prefix tree.
type bookNode struct {
	children   map[int]*bookNode
	selectable bool
}

type FusekiBook struct {
	root       bookNode
	size       int
	lines      int
	firstMoves []int
}

// bookSymmetry transforms a move according to one of
// the eight symmetries of the square board.
// Uses Hobot's board indexing, including smaller boards.
func bookSymmetry(pt, size, symmetry int) int {
	if pt == Pass {
		return Pass
	}
	row := pt/W - (N - size + 1)
	col := pt%W - 1
	if symmetry&4 != 0 {
		row, col = col, row
	}
	if symmetry&1 != 0 {
		col = size - 1 - col
	}
	if symmetry&2 != 0 {
		row = size - 1 - row
	}
	return (row+N-size+1)*W + col + 1
}

// Insert one transformed opening sequence.
func (book *FusekiBook) insert(moves []int, selectable []bool, symmetry int) {
	node := &book.root
	for i, move := range moves {
		pt := bookSymmetry(move, book.size, symmetry)
		if node.children == nil {
			node.children = make(map[int]*bookNode)
		}
		child := node.children[pt]
		if child == nil {
			child = &bookNode{}
			node.children[pt] = child
		}
		// An unrestricted occurrence enables this continuation.
		child.selectable = child.selectable || selectable[i]
		node = child
	}
}

// LoadFusekiBook loads an external text file.
// Each nonempty line contains a sequence of GTP
// coordinates, starting with Black. Comments begin with #.
// A trailing ? marks a move as reply-only (never selected).
func LoadFusekiBook(filename string, size int) (*FusekiBook, error) {
	if size < 2 || size > N {
		return nil, fmt.Errorf("invalid book board size: %d", size)
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	book := &FusekiBook{size: size}
	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := scanner.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		moves := make([]int, 0, len(fields))
		selectable := make([]bool, 0, len(fields))
		// Validate the original opening sequence.
		pos := NewPosition(size)
		for _, field := range fields {
			field = strings.ToUpper(field)
			allowed := !strings.HasSuffix(field, "?")
			field = strings.TrimSuffix(field, "?")
			// GTP coordinates skip the letter I.
			if field == "" || field[0] == 'I' || strings.Contains(field, "?") {
				return nil, fmt.Errorf("%s:%d: invalid coordinate %s", filename, lineNumber, field)
			}
			pt, err := VertexFromString(field, size)
			if err != nil || pt == Pass {
				return nil, fmt.Errorf("%s:%d: invalid book move %s", filename, lineNumber, field)
			}
			if !pos.Play(pt) {
				return nil, fmt.Errorf("%s:%d: illegal book move %s", filename, lineNumber, field)
			}
			moves = append(moves, pt)
			selectable = append(selectable, allowed)
		}
		// Remember distinct first moves in their original orientation.
		found := false
		for _, pt := range book.firstMoves {
			if pt == moves[0] {
				found = true
				break
			}
		}
		if !found && selectable[0] {
			book.firstMoves = append(book.firstMoves, moves[0])
		}
		// Keep all eight symmetries for replies and later moves.
		for symmetry := 0; symmetry < 8; symmetry++ {
			book.insert(moves, selectable, symmetry)
		}
		book.lines++
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return book, nil
}

// Candidates returns all distinct legal book moves
// matching the entire game history. Reply-only moves are matched
// in history but are excluded from selectable continuations.
func (book *FusekiBook) Candidates(p *Position, history []int) []int {
	if book == nil || p.Size != book.size {
		return nil
	}
	if len(history) != p.Moves {
		return nil
	}
	// Preserve the original orientation of the first Black move.
	if len(history) == 0 {
		var moves []int
		for _, pt := range book.firstMoves {
			if p.IsLegal(pt) {
				moves = append(moves, pt)
			}
		}
		sort.Ints(moves)
		return moves
	}
	node := &book.root
	for _, move := range history {
		node = node.children[move]
		if node == nil {
			return nil
		}
	}
	var moves []int
	for move, child := range node.children {
		if child.selectable && p.IsLegal(move) {
			moves = append(moves, move)
		}
	}
	// Sorting preserves deterministic seeded randomness.
	sort.Ints(moves)
	return moves
}

// Pick chooses uniformly among distinct legal book moves.
// The first Black move is selected only from the original
// untransformed book lines; subsequent moves use all symmetries.
// Pass is returned when no book move is available.
func (book *FusekiBook) Pick(p *Position, history []int, rng *rand.Rand) int {
	moves := book.Candidates(p, history)
	if len(moves) == 0 {
		return Pass
	}
	return moves[rng.Intn(len(moves))]
}

// Lines returns the number of original book lines,
// before symmetry expansion.
func (book *FusekiBook) Lines() int {
	if book == nil {
		return 0
	}
	return book.lines
}
