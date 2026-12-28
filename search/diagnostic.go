package search

import (
	"fmt"
	. "hobot-go/board"
	"sort"
	"strings"
)

func DiagnoseVisits(root *Node) string {
	if root == nil || root.Children == nil {
		return "No search results available.\n"
	}

	children := append([]*Node(nil), root.Children...)

	sort.SliceStable(children, func(i, j int) bool {
		if children[i].Visits != children[j].Visits {
			return children[i].Visits > children[j].Visits
		}
		return children[i].Move < children[j].Move
	})

	percent := func(wins, visits float64) string {
		if visits <= 0 {
			return "-"
		}
		return fmt.Sprintf("%.1f%%", 100*wins/visits)
	}

	var out strings.Builder

	fmt.Fprintf(&out, "Search visits: %d\n", root.Visits)
	fmt.Fprintf(&out,
		"%-6s %13s %7s %15s %7s %13s %7s %8s %13s\n",
		"Move", "Raw W/V", "Raw%",
		"With priors", "Total%",
		"AMAF W/V", "AMAF%", "Urgency",
		"Prior W/V")

	for _, ch := range children {
		rawVisits := float64(ch.Visits)
		totalWins := ch.Wins + ch.PriorWins
		totalVisits := rawVisits + ch.PriorVisits
		amafVisits := ch.AmafVisits

		raw := fmt.Sprintf("%.1f/%d",
			ch.Wins, ch.Visits)

		total := fmt.Sprintf("%.1f/%.1f",
			totalWins, totalVisits)

		amaf := fmt.Sprintf("%.1f/%.1f",
			ch.AmafWins, ch.AmafVisits)

		prior := fmt.Sprintf("%.1f/%.1f",
			ch.PriorWins, ch.PriorVisits)

		fmt.Fprintf(&out,
			"%-6s %13s %7s %15s %7s %13s %7s %8.3f %13s\n",
			CoordToString(ch.Move),
			raw,
			percent(ch.Wins, rawVisits),
			total,
			percent(totalWins, totalVisits),
			amaf,
			percent(ch.AmafWins, amafVisits),
			ch.urgency(root.Visits),
			prior,
		)
	}

	fmt.Fprintln(&out)
	fmt.Fprintln(&out,
		"Raw = actual wins/visits, without virtual priors.")
	fmt.Fprintln(&out,
		"With priors = actual + virtual wins/visits.")
	fmt.Fprintln(&out,
		"AMAF = all-moves-as-first wins/visits.")
	fmt.Fprintln(&out,
		"Urgency = final selection score combining direct and AMAF estimates.")
	fmt.Fprintln(&out,
		"Rows are sorted by actual visits.")

	return out.String()
}