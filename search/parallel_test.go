package search

import (
	"fmt"
	. "hobot-go/board"
	"hobot-go/params"
	"reflect"
	"testing"
	"time"
)

func checkCompletedTree(t *testing.T, n *Node) {
	t.Helper()
	if n.InFlight != 0 {
		t.Fatalf("move %d retains %d pending rollouts", n.Move, n.InFlight)
	}
	if n.Wins < 0 || n.Wins > float64(n.Visits) {
		t.Fatalf("invalid win/visit totals at %d: %f/%d", n.Move, n.Wins, n.Visits)
	}
	if n.AmafWins < 0 || n.AmafWins > n.AmafVisits {
		t.Fatalf("invalid AMAF totals at %d: %f/%f", n.Move, n.AmafWins, n.AmafVisits)
	}
	for _, ch := range n.Children {
		checkCompletedTree(t, ch)
	}
}

func TestParallelSimulationBudget(t *testing.T) {
	old := params.SearchThreads
	defer func() { params.SearchThreads = old }()
	p := NewPosition(9)
	for _, threads := range []int{1, 2, 4} {
		params.SearchThreads = threads
		for _, budget := range []int{1, 7, 128, 600} {
			t.Run(fmt.Sprintf("%d_threads_%d_sims", threads, budget), func(t *testing.T) {
				move, root := SearchMute(p, budget, 1, false)
				if root.Visits != budget || root.Stats.Simulations != budget {
					t.Fatalf("wanted %d simulations, got %d visits and %d samples",
						budget, root.Visits, root.Stats.Simulations)
				}
				if move != Pass && !p.IsLegal(move) {
					t.Fatalf("search selected illegal move %d", move)
				}
				sum := 0
				for _, ch := range root.Children {
					sum += ch.Visits
				}
				if sum != budget {
					t.Fatalf("root children have %d visits, expected %d", sum, budget)
				}
				s := root.Stats
				if s.OwnershipSamples+s.MercyBreaks+s.MoveLimit != budget {
					t.Fatal("rollout termination totals do not match simulation count")
				}
				if s.OwnershipResultSum > s.OwnershipSamples ||
					s.OwnershipResultSum < -s.OwnershipSamples {
					t.Fatal("invalid ownership result sum")
				}
				for pt, v := range s.Ownership {
					if v > s.OwnershipSamples || v < -s.OwnershipSamples ||
						s.OwnershipResultProduct[pt] > s.OwnershipSamples ||
						s.OwnershipResultProduct[pt] < -s.OwnershipSamples {
						t.Fatalf("invalid ownership statistics at %d", pt)
					}
				}
				checkCompletedTree(t, root)
			})
		}
	}
}

func TestSerialSearchRepeatable(t *testing.T) {
	old := params.SearchThreads
	defer func() { params.SearchThreads = old }()
	params.SearchThreads = 1
	p := NewPosition(9)
	a, r1 := SearchMute(p, 128, 1, false)
	b, r2 := SearchMute(p, 128, 1, false)
	if a != b || !reflect.DeepEqual(r1, r2) {
		t.Fatal("serial search is not repeatable")
	}
}

func TestParallelExpiredDeadline(t *testing.T) {
	old := params.SearchThreads
	defer func() { params.SearchThreads = old }()
	params.SearchThreads = 4
	p := NewPosition(9)
	_, root := searchWithDeadline(p, 0, 1, false, false,
		time.Now().Add(-time.Second), nil)
	if root.Visits != 0 || root.Stats.Simulations != 0 {
		t.Fatal("expired deadline launched rollouts")
	}
	checkCompletedTree(t, root)
}
