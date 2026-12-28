package board

import "sort"

// virtualNeighbors emits same-color stones in other blocks joined by a
// recognized local connection. It reads only the neighborhood of pt.
// A block in atari is not virtually connected (a conservative heuristic).
// Duplicate edges are harmless; all rules are symmetric.
func (p *Position) virtualNeighbors(pt int, visit func(int)) {
	b := p.Block[pt]
	if b == 0 || p.NLibs[b] < 2 {
		return
	}
	c := p.Color[pt]
	emit := func(q int) {
		if p.Valid(q) && p.Color[q] == c && p.Block[q] != b && p.NLibs[p.Block[q]] >= 2 {
			visit(q)
		}
	}
	for k, d := range Offsets {
		side := Offsets[(k+1)&3]
		// Diagonal: both intervening intersections are empty.
		if p.Color[pt+d] == Empty && p.Color[pt+side] == Empty {
			emit(pt + d + side)
		}
		gap := pt + d
		if p.Color[gap] != Empty {
			continue
		}
		// Bamboo: two parallel one-point jumps, with solid sides.
		q := gap + d
		if p.Valid(q) && p.Color[q] == c {
			for _, s := range [2]int{side, -side} {
				if p.Color[pt+s] == c && p.Color[gap+s] == Empty && p.Color[q+s] == c {
					emit(q)
					break
				}
			}
		}
		// Shared eye or unpeeped tiger mouth. A tiger mouth has three
		// friendly neighbors and one empty neighbor, without an enemy peep.
		connected := p.Eye(gap) == c
		if !connected {
			friendly, empty := 0, 0
			for _, e := range Offsets {
				switch p.Color[gap+e] {
				case c:
					friendly++
				case Empty:
					empty++
				}
			}
			connected = friendly == 3 && empty == 1
		}
		if connected {
			for _, e := range Offsets {
				emit(gap + e)
			}
		}
	}
}

// GroupAt returns the stones in the virtual group containing start, in
// board-index order. No whole-board scan or persistent group map is needed.
// The result is a locality heuristic, not a proof of connection or life.
func (p *Position) GroupAt(start int) []int {
	if !p.Valid(start) || p.Block[start] == 0 {
		return nil
	}
	var seen [BoardSize]bool
	stones := []int{start}
	seen[start] = true
	add := func(q int) {
		if !seen[q] {
			seen[q] = true
			stones = append(stones, q)
		}
	}
	for i := 0; i < len(stones); i++ {
		pt := stones[i]
		for _, d := range Offsets {
			q := pt + d
			if p.Block[q] == p.Block[pt] {
				add(q)
			}
		}
		p.virtualNeighbors(pt, add)
	}
	sort.Ints(stones)
	return stones
}