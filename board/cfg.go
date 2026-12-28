package board

// Common-fate graph (CFG) is a representation of the Go board
// in which each connected string of stones is treated as a single
// entity. Moving within a string costs zero, while moving between
// other orthogonally adjacent intersections costs one.
//
// CFG distance measures structural rather than geometric proximity.
// Hobot uses it to reward moves near the group affected by last move.
// This encourages locally relevant continuations during tree search.

// intDeque is a double-ended queue. In this particular implementation
// you can add elements both to its head and tail, and remove them from its head.

// Common Fate Graph: distances one, two and three from the last move.
// Distance zero (stones in the same connected color group) gets no bonus.
var PriorCFG = [...]float64{24, 22, 8}

type intDeque struct {
	buf        []int
	head, tail int
	size       int
}

func (q *intDeque) empty() bool {
	return q.size == 0
}

func (q *intDeque) grow() {
	n := len(q.buf) * 2
	if n == 0 {
		n = 32
	}

	buf := make([]int, n)
	for i := 0; i < q.size; i++ {
		buf[i] = q.buf[(q.head+i)%len(q.buf)]
	}

	q.buf = buf
	q.head = 0
	q.tail = q.size
}

func (q *intDeque) pushFront(v int) {
	if q.size == len(q.buf) {
		q.grow()
	}

	q.head--
	if q.head < 0 {
		q.head = len(q.buf) - 1
	}
	q.buf[q.head] = v
	q.size++
}

func (q *intDeque) pushBack(v int) {
	if q.size == len(q.buf) {
		q.grow()
	}

	q.buf[q.tail] = v
	q.tail++
	if q.tail == len(q.buf) {
		q.tail = 0
	}
	q.size++
}

func (q *intDeque) popFront() int {
	v := q.buf[q.head]
	q.head++
	if q.head == len(q.buf) {
		q.head = 0
	}
	q.size--
	return v
}

// CFGDistances computes common-fate graph distances from start.
// Moving within one connected stone block costs zero;
// every other orthogonal crossing costs one. The function returns
// a board-sized array of distances, with -1 marking off-board points
// and points beyond the configured distance limit (or an invalid start).
func (p *Position) CFGDistances(start int) [BoardSize]int {
	return p.cfgDistances(start, false)
}

// GroupCFGDistances adds zero-cost virtual connections to ordinary CFG.
// Connections are inspected only at stones reached by the traversal.
func (p *Position) GroupCFGDistances(start int) [BoardSize]int {
	return p.cfgDistances(start, true)
}

func (p *Position) cfgDistances(start int, groups bool) [BoardSize]int {

	// Clear distance table
	var dist [BoardSize]int
	for i := range dist {
		dist[i] = -1
	}

	// Not a move to calculate CFG for.
	if start == Pass || !p.Valid(start) {
		return dist
	}

	// Initialize the double entry queue
	// with the starting vertex at distance zero.
	var deque intDeque
	dist[start] = 0
	deque.pushFront(start)

	for !deque.empty() {
		pt := deque.popFront()
		d0 := dist[pt]
		block := p.Block[pt]
		if groups && block != 0 {
			p.virtualNeighbors(pt, func(next int) {
				if dist[next] < 0 || dist[next] > d0 {
					dist[next] = d0
					deque.pushFront(next)
				}
			})
		}

		for _, offset := range Offsets {
			next := pt + offset

			// Padded board guarantees that orthogonal neighbours exist;
			// non-board points are marked Out.
			if p.Color[next] == Out {
				continue
			}

			// Default cost of moving between vertices not belonging
			// to the same string of stones.
			cost := 1

			// Cost of moving between stones of the same string is 0;
			// CFG distance treats a string as one entity.
			if block != 0 && block == p.Block[next] {
				cost = 0
			}

			candidate := d0 + cost

			// We strayed too far, and don't need bigger distance.
			if candidate > len(PriorCFG) {
				continue
			}

			// Skip paths that do not improve the known distance.
			if dist[next] >= 0 && dist[next] <= candidate {
				continue
			}

			dist[next] = candidate

			// Prioritize zero-cost transitions using 0-1 breadth-first search.
			if cost == 0 {
				deque.pushFront(next)
			} else {
				deque.pushBack(next)
			}
		}
	}

	return dist
}

// CFGPrior returns a virtual-win and virtual-visit bonus, or zero
// for distances outside the configured range.
func CFGPrior(distance int) float64 {
	if distance < 1 || distance > len(PriorCFG) {
		return 0
	}
	return PriorCFG[distance-1]
}
