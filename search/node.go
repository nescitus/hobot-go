package search

import (
	"fmt"
	. "hobot-go/board"
	. "hobot-go/params"
	"math"
	"strings"
)

type Node struct {
	Move                   int
	Visits                 int
	InFlight               int // pending rollouts; coordinator only
	Wins                   float64
	PriorVisits, PriorWins float64
	AmafVisits             float64
	AmafWins               float64
	Children               []*Node
	Stats                  *SearchStats // non-nil on the root only
}

func newNode(m int) *Node { 
	return &Node{Move: m, PriorVisits: PriorEven, PriorWins: PriorEven / 2} 
}

func (n *Node) urgency(parentVisits int) float64 {
	effectiveVisits := n.Visits + VirtualLossVisits*n.InFlight
	v := float64(effectiveVisits) + n.PriorVisits
	q := (n.Wins + n.PriorWins) / v

	// AMAF heuristic with reduced influence.
	if n.AmafVisits > 0 {
		a := n.AmafVisits
		beta := a / (a + v + v*a/RaveEquivalent)
		beta *= AmafWeight

		q = (1-beta)*q + beta*n.AmafWins/a
	}

	// Award exploration of promising moves
	priorQ := n.PriorWins / n.PriorVisits

	exploration := ExplorationConstant * priorQ *
		math.Sqrt(math.Log(float64(parentVisits)+1) /
			(float64(effectiveVisits)+1))

	return q + exploration
}

// Raw wins/visits updaters

func (n *Node) addWin(v float64) {
	n.PriorVisits += v
	n.PriorWins += v
}

func (n *Node) addLoss(v float64) {
	n.PriorVisits += v
}

func (n *Node) addPrior(v, w float64) {
	n.PriorVisits += v
	n.PriorWins += w
}

func (n *Node) resetPrior(v, w float64) {
	n.PriorVisits = v
	n.PriorWins = w
}


func (n *Node) choose() *Node {
	var best *Node
	bestScore := -1.0

	for _, child := range n.Children {
		score := child.urgency(n.Visits + VirtualLossVisits*n.InFlight)

		if score > bestScore {
			bestScore = score
			best = child
		}
	}

	return best
}

// best picks the node with the most visits
func (n *Node) best() *Node {
	var best *Node
	for _, ch := range n.Children {
		if best == nil || ch.Visits > best.Visits {
			best = ch
		}
	}
	return best
}

func (n *Node) WinRate() float64 {
	if n == nil || n.Visits == 0 {
		return 0.5
	}
	return math.Max(0, math.Min(1, n.Wins/float64(n.Visits)))
}

// ShouldResign tests the empirical win rate of the selected move.
func (n *Node) ShouldResign(move int) bool {
	if n == nil {
		return false
	}

	for _, ch := range n.Children {
		if ch.Move == move {
			return ch.Visits >= MinResignVisits &&
				ch.WinRate() < ResignThreshold
		}
	}

	return false
}

// A visit-count lead is decisive only if strictly greater than all remaining
// simulations plus the runner-up's visits. A tie must not terminate search.
func (n *Node) visitLeadDecisive(remaining int) bool {
	best, second := -1, -1
	for _, ch := range n.Children {
		v := ch.Visits
		if v > best {
			second, best = best, v
		} else if v > second {
			second = v
		}
	}
	return best >= 0 && (second < 0 || best-second > remaining)
}

// VisitsGFX displays root move visits using square-root
// scaling relative to the most visited board move.
func (n *Node) VisitsGFX(p *Position) string {
	if n == nil || n.Visits == 0 {
		return "TEXT No search visits available"
	}

	var values [BoardSize]int
	maxVisits := 0
	passVisits := 0

	for _, ch := range n.Children {
		if ch.Move == Pass {
			passVisits = ch.Visits
			continue
		}

		values[ch.Move] = ch.Visits

		if ch.Visits > maxVisits {
			maxVisits = ch.Visits
		}
	}

	scale := 1.0

	if maxVisits > 0 {
		scale = 1.0 / float64(maxVisits)
	}

	var out strings.Builder
	out.WriteString("INFLUENCE")

	p.Points(func(pt int) {
		value := math.Sqrt(float64(values[pt]) * scale)

		fmt.Fprintf(&out, " %s %.3f",
			CoordToString(pt), value)
	})

	fmt.Fprintf(&out,
		"\nTEXT Root visits: %d simulations, max %d, pass %d (sqrt scaling)",
		n.Visits, maxVisits, passVisits)

	return out.String()
}
