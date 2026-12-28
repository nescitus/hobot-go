package board

import (
	"fmt"
	"math/bits"
	"strings"
)

// The indexing and block/liberty model follow Michi-c2.
// N is the maximum supported board size; size can be 9, 13 or 19.
const (
	N               = 19
	W               = N + 1
	BoardSize       = (N+1)*(N+2) + 1
	MaxBlocks       = 256
	LibWords        = (BoardSize + 63) / 64
	Pass            = 0
	Empty     uint8 = 0
	Out       uint8 = 1
	White     uint8 = 2
	Black     uint8 = 3
)

var Offsets = [4]int{-W, 1, W, -1}
var diagonals = [4]int{-N, W + 1, N, -W - 1}

func Other(c uint8) uint8 { return c ^ 1 }

// Position represents blocks of orthogonally connected stones.
//
// Block maps intersections to block IDs.
// BlockHead and NextStone form circular lists of member stones.
// BSize stores the number of stones in each block.
// Libs stores distinct liberties as bitsets.
// NLibs caches their population counts.
//
// Block ID zero is reserved. Inactive liberty rows may contain
// stale data after partial position copying and are cleared
// before block allocation.

// positionCore contains everything except the liberty bitsets. Keeping it
// contiguous lets tactical reading copy all board metadata in one assignment.
type positionCore struct {
	BlockHead                    [MaxBlocks]uint16 // A representative stone of each active block.
	NextStone                    [BoardSize]uint16 // Circular successor; zero for nonstones.
	Color                        [BoardSize]uint8
	Env4, Env4D                  [BoardSize]uint8
	Block                        [BoardSize]uint8
	NLibs                        [MaxBlocks]uint16
	BSize                        [MaxBlocks]uint16
	freeBlocks                   [MaxBlocks / 64]uint64 // Set bits identify available block IDs.
	Size, Moves                  int
	Komi                         float64
	ToPlay                       uint8
	Ko, Last, Last2, Last3, Last4 int
	Captures                     [2]int // [0] white, [1] black
}

type Position struct {
	positionCore
	Libs [MaxBlocks][LibWords]uint64
}

func NewPosition(size int) Position {
	if size < 2 || size > N {
		panic("invalid board size")
	}
	var p Position
	p.Size, p.ToPlay, p.Komi = size, Black, 7.5
	for i := range p.freeBlocks {
		p.freeBlocks[i] = ^uint64(0)
	}
	p.freeBlocks[0] &^= 1 // Block zero is reserved.
	for i := range p.Color {
		p.Color[i] = Out
	}
	for row := N - size + 1; row <= N; row++ {
		for col := 1; col <= size; col++ {
			p.Color[row*W+col] = Empty
		}
	}
	for row := N - size + 1; row <= N; row++ {
		for col := 1; col <= size; col++ {
			pt := row*W + col
			p.initEnv(pt)
		}
	}
	return p
}

func (p *Position) Points(fn func(pt int)) {
	for row := N - p.Size + 1; row <= N; row++ {
		for col := 1; col <= p.Size; col++ {
			fn(row*W + col)
		}
	}
}

func (p *Position) Valid(pt int) bool { 
	return pt > 0 && pt < BoardSize && p.Color[pt] != Out 
}

func (p *Position) initEnv(pt int) {
	if pt < 0 || pt >= BoardSize {
		return
	}
	var a, b uint8
	for k, d := range Offsets {
		at := pt + d
		if at >= 0 && at < BoardSize {
			v := p.Color[at]
			a |= ((v>>1)<<4 | (v & 1)) << k
		}
	}
	for k, d := range diagonals {
		at := pt + d
		if at >= 0 && at < BoardSize {
			v := p.Color[at]
			b |= ((v>>1)<<4 | (v & 1)) << k
		}
	}
	p.Env4[pt] = a
	p.Env4D[pt] = b
}

// setColor changes the color of an intersection and incrementally
// updates the cached orthogonal and diagonal environments using XOR.
// These caches accelerate 3x3 pattern matching.
func (p *Position) setColor(pt int, c uint8) {
	old := p.Color[pt]
	if old == c {
		return
	}

	p.Color[pt] = c

	// XOR difference between the old and new encoded colors.
	delta := old ^ c
	code := ((delta >> 1) << 4) | (delta & 1)

	for k, d := range Offsets {
		at := pt + d
		if at >= 0 && at < BoardSize {
			p.Env4[at] ^= code << uint((k+2)&3)
		}
	}

	for k, d := range diagonals {
		at := pt + d
		if at >= 0 && at < BoardSize {
			p.Env4D[at] ^= code << uint((k+2)&3)
		}
	}
}

func libMask(pt int) (word int, mask uint64) {
	return pt >> 6, uint64(1) << uint(pt&63)
}

func (p *Position) addLib(b uint8, pt int) {
	if b == 0 || p.BSize[b] == 0 {
		return
	}
	word, mask := libMask(pt)
	if p.Libs[b][word]&mask == 0 {
		p.Libs[b][word] |= mask
		p.NLibs[b]++
	}
}

func (p *Position) removeLib(b uint8, pt int) {
	if b == 0 || p.BSize[b] == 0 {
		return
	}
	word, mask := libMask(pt)
	if p.Libs[b][word]&mask != 0 {
		p.Libs[b][word] &^= mask
		p.NLibs[b]--
	}
}

// newBlock reserves the lowest available nonzero block ID.
func (p *Position) newBlock() uint8 {
	for i, word := range p.freeBlocks {
		if word != 0 {
			bit := bits.TrailingZeros64(word)
			p.freeBlocks[i] = word & (word - 1)
			id := uint8(i*64 + bit)
			// A reused tactical stack slot may contain stale liberty
			// bits beyond the copied prefix. Never activate such a row
			// without clearing it first.
			p.Libs[id] = [LibWords]uint64{}
			return id
		}
	}
	panic("out of block IDs")
}

// releaseBlock makes a retired block ID available again.
func (p *Position) releaseBlock(b uint8) {
	word, mask := libMask(int(b))
	p.freeBlocks[word] |= mask
}

func (p *Position) mergeBlocks(a, b uint8) {
	if a == b || b == 0 {
		return
	}

	// Relabel only the stones of the retired block, preserving a's ID.
	ha, hb := p.BlockHead[a], p.BlockHead[b]
	for pt := hb; ; {
		p.Block[pt] = a
		pt = p.NextStone[pt]
		if pt == hb {
			break
		}
	}

	// Splice the two circular lists by exchanging their successors.
	p.NextStone[ha], p.NextStone[hb] = p.NextStone[hb], p.NextStone[ha]
	p.BlockHead[b] = 0

	p.BSize[a] += p.BSize[b]
	for i := 0; i < LibWords; i++ {
		p.Libs[a][i] |= p.Libs[b][i]
		p.Libs[b][i] = 0
	}
	p.BSize[b] = 0
	p.NLibs[b] = 0
	p.releaseBlock(b)
	n := 0
	for _, w := range p.Libs[a] {
		n += bits.OnesCount64(w)
	}
	p.NLibs[a] = uint16(n)
}

func (p *Position) captureBlock(b uint8, isFast bool) (count int, single int) {
	// Collect captured stones from the circular list, not the board.
	// Keep the two-phase removal and liberty restoration unchanged.
	var stones [BoardSize]int
	count = int(p.BSize[b])
	pt := p.BlockHead[b]
	for i := 0; i < count; i++ {
		stones[i] = int(pt)
		// Preserve the old return convention: highest board index.
		if int(pt) > single {
			single = int(pt)
		}
		pt = p.NextStone[pt]
	}
	p.BlockHead[b] = 0

	for i := 0; i < count; i++ {
		pt := stones[i]
		p.Block[pt] = 0
		p.NextStone[pt] = 0
		if isFast {
			p.Color[pt] = Empty
		} else {
			p.setColor(pt, Empty)
		}

	}
	p.BSize[b] = 0
	p.NLibs[b] = 0
	p.Libs[b] = [LibWords]uint64{}
	p.releaseBlock(b)
	for i := 0; i < count; i++ {
		pt := stones[i]
		for _, d := range Offsets {
			v := pt + d
			if v >= 0 && v < BoardSize {
				p.addLib(p.Block[v], pt)
			}
		}
	}
	return
}

func (p *Position) String() string {
	var s strings.Builder
	for row := N - p.Size + 1; row <= N; row++ {
		fmt.Fprintf(&s, "%2d ", N-row+1)
		for col := 1; col <= p.Size; col++ {
			c := '.'
			switch p.Color[row*W+col] {
			case Black:
				c = 'X'
			case White:
				c = 'O'
			}
			s.WriteRune(c)
			s.WriteByte(' ')
		}
		s.WriteByte('\n')
	}
	s.WriteString("   ")
	for i := 0; i < p.Size; i++ {
		col := i
		if col >= 8 {
			col++
		}
		s.WriteByte(byte('A' + col))
		s.WriteByte(' ')
	}
	s.WriteByte('\n')
	return s.String()
}
func VertexFromString(s string, size int) (int, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "PASS" {
		return Pass, nil
	}
	if len(s) < 2 {
		return 0, fmt.Errorf("invalid vertex %q", s)
	}
	col := int(s[0]-'A') + 1
	if s[0] >= 'I' {
		col--
	}
	var row int
	if _, err := fmt.Sscanf(s[1:], "%d", &row); err != nil || col < 1 || col > size || row < 1 || row > size {
		return 0, fmt.Errorf("invalid vertex %q", s)
	}
	return (N-row+1)*W + col, nil
}

func CoordToString(pt int) string {
	if pt == Pass {
		return "pass"
	}
	col := pt % W
	row := N - pt/W + 1
	if col >= 9 {
		col++
	}
	return fmt.Sprintf("%c%d", 'A'+col-1, row)
}

// Verify the incremental group map against an independent floodfill.
func (p *Position) Verify() error {
	var seen [BoardSize]bool
	for i := 0; i < BoardSize; i++ {
		if p.Color[i] != Black && p.Color[i] != White {
			if p.Block[i] != 0 {
				return fmt.Errorf("nonstone %d has block", i)
			}
			if p.NextStone[i] != 0 {
				return fmt.Errorf("nonstone %d has a list link", i)
			}
			continue
		}
		id := p.Block[i]
		if id == 0 || p.BSize[id] == 0 {
			return fmt.Errorf("stone %d has no block", i)
		}
		if seen[i] {
			continue
		}
		color := p.Color[i]
		var stack [BoardSize]int
		stack[0] = i
		count, top := 0, 1
		var libs [LibWords]uint64
		seen[i] = true
		for top > 0 {
			top--
			x := stack[top]
			count++
			if p.Block[x] != id {
				return fmt.Errorf("group ID inconsistency at %d", x)
			}
			for _, d := range Offsets {
				v := x + d
				if p.Color[v] == Empty {
					word, mask := libMask(v)
					libs[word] |= mask
				} else if p.Color[v] == color && !seen[v] {
					seen[v] = true
					stack[top] = v
					top++
				}
			}
		}
		if count != int(p.BSize[id]) {
			return fmt.Errorf("block %d size %d != %d", id, p.BSize[id], count)
		}
		n := 0
		for j, w := range libs {
			n += bits.OnesCount64(w)
			if w != p.Libs[id][j] {
				return fmt.Errorf("block %d liberty bits differ", id)
			}
		}
		if n != int(p.NLibs[id]) {
			return fmt.Errorf("block %d liberties %d != %d", id, p.NLibs[id], n)
		}
	}
	// Check that block availability agrees with the group sizes.
	if p.freeBlocks[0]&1 != 0 {
		return fmt.Errorf("block zero marked as available")
	}
	for i := 1; i < MaxBlocks; i++ {
		word, mask := libMask(i)
		isFree := p.freeBlocks[word]&mask != 0
		if isFree != (p.BSize[i] == 0) {
			return fmt.Errorf("block %d: availability mismatch", i)
		}
	}
	// Independently verify the circular lists against the board map.
	var listed [BoardSize]bool
	for id := 0; id < MaxBlocks; id++ {
		head := int(p.BlockHead[id])
		size := int(p.BSize[id])
		if id == 0 || size == 0 {
			if head != 0 {
				return fmt.Errorf("inactive block %d has a list head", id)
			}
			continue
		}
		pt := head
		for k := 0; k < size; k++ {
			if !p.Valid(pt) || int(p.Block[pt]) != id || listed[pt] {
				return fmt.Errorf("block %d: invalid or repeated list stone %d", id, pt)
			}
			listed[pt] = true
			pt = int(p.NextStone[pt])
		}
		if pt != head {
			return fmt.Errorf("block %d: circular list does not close", id)
		}
	}
	for pt, id := range &p.Block {
		if (id != 0) != listed[pt] {
			return fmt.Errorf("point %d: list membership mismatch", pt)
		}
	}
	return nil
}
