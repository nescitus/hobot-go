package search

import (
	"fmt"
	. "hobot-go/board"
	"os"
	"sort"
)

// reportSearch prints the most visited root moves. WinRate is the empirical
// win fraction for the player who makes each move, not RAVE urgency.
// Write to stderr: stdout is reserved for GTP responses.
func reportSearch(root *Node, simulations int) {
	moves := append([]*Node(nil), root.Children...)

	sort.Slice(moves, func(i, j int) bool {
		if moves[i].Visits != moves[j].Visits {
			return moves[i].Visits > moves[j].Visits
		}
		return moves[i].urgency(root.Visits) >
			moves[j].urgency(root.Visits)
	})

	if len(moves) > 4 {
		moves = moves[:4]
	}

	fmt.Fprintf(os.Stderr, "info sims %d", simulations)

	for i, ch := range moves {
		fmt.Fprintf(os.Stderr, "  %d:%s %.1f%% (%d)",
			i+1, CoordToString(ch.Move), 100*ch.WinRate(), ch.Visits)
	}

	fmt.Fprintln(os.Stderr)
}

// reportPriors prints the four moves with the highest initial urgency.
func reportPriors(root *Node) {
	moves := append([]*Node(nil), root.Children...)

	sort.SliceStable(moves, func(i, j int) bool {
		return moves[i].urgency(root.Visits) >
			moves[j].urgency(root.Visits)
	})

	if len(moves) > 4 {
		moves = moves[:4]
	}

	fmt.Fprint(os.Stderr, "info sims 0")

	for i, ch := range moves {
		fmt.Fprintf(os.Stderr, "  %d:%s %.1f%% (0)",
			i+1,
			CoordToString(ch.Move),
			100*ch.urgency(root.Visits))
	}

	fmt.Fprintln(os.Stderr, " [prior]")
}

// PrincipalVariation returns the most visited continuation
// through the explored search tree.
//
// A nonpositive maxLen means no length restriction.
// Unvisited nodes are excluded.
func (n *Node) PrincipalVariation(maxLen int) []int {
	var pv []int

	for n != nil && (maxLen <= 0 || len(pv) < maxLen) {
		ch := n.best()

		if ch == nil || ch.Visits == 0 {
			break
		}

		pv = append(pv, ch.Move)
		n = ch
	}

	return pv
}

// reportPV prints the current principal variation.
func reportPV(root *Node) {
	pv := root.PrincipalVariation(20)

	fmt.Fprint(os.Stderr, "info pv")

	for _, move := range pv {
		fmt.Fprintf(os.Stderr, " %s", CoordToString(move))
	}

	fmt.Fprintln(os.Stderr)
}