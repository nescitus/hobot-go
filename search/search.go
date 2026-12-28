package search

import (
	"fmt"
	. "hobot-go/board"
	. "hobot-go/params"
	"math/rand"
	"os"
	"sort"
	"time"
)

// Data for "all moves as first" (AMAF) heuristics.
type amafMove struct {
	Point int
	Side  uint8
}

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

// Search runs Monte Carlo Tree Search with unweighted RAVE/AMAF.
// Each point contributes at most once per node, using the color of its
// first occurrence after that node. Passes do not receive AMAF credit.
func Search(p Position, simulations int, seed int64) (int, *Node) {
	return searchRun(p, simulations, seed, true, UseEarlySearchStop)
}

// search optionally suppresses progress reporting for benchmarks.
func SearchMute(p Position, simulations int, seed int64, report bool) (int, *Node) {
	return searchRun(p, simulations, seed, report, false)
}

// searchRun runs a search limited by the number of simulations, stopping when
// the second move cannot overtake the first.
func searchRun(p Position, simulations int, seed int64, report, earlyStop bool) (int, *Node) {
	return searchWithDeadline(p, simulations, seed, report, earlyStop, time.Time{})
}

// SearchTimed searches until the deadline, without a simulation limit or early stopping.
func SearchTimed(p Position, deadline time.Time, seed int64) (int, *Node) {
	return searchWithDeadline(p, 0, seed, true, false, deadline)
}

func searchWithDeadline(p Position, simulations int, seed int64, report, earlyStop bool, deadline time.Time) (int, *Node) {
	timed := !deadline.IsZero()
	if timed {
		earlyStop = false
	}
	root := newNode(Pass)

	// stats tied to root
	statistics := &SearchStats{}
	root.Stats = statistics

	if p.Moves >= 2 && p.Last == Pass && p.Last2 == Pass {
		return Pass, root
	}
	rng := rand.New(rand.NewSource(seed))
	root.expand(&p, rng)
	criticality := newRootCriticality(root)

	// Report the strongest initial priors (useful for debugging).
	if report {
		reportPriors(root)
	}

	// With zero simulations, select using the initial priors only.
	if !timed && simulations <= 0 {
		return root.choose().Move, root
	}

	for i := 0; timed || i < simulations; i++ {
		if timed && !time.Now().Before(deadline) {
			break
		}
		work := p
		path := make([]*Node, 1, 64)
		path[0] = root

		// Record the chronological tree and playout moves, including passes.
		// moves[k] is the move selected from path[k] (if it is a tree move).
		moves := make([]amafMove, 0, 3*p.Size*p.Size)

		passCount := 0
		if work.Last == Pass && work.Moves > 0 {
			passCount = 1
			if work.Moves > 1 && work.Last2 == Pass {
				passCount = 2
			}
		}

		// Selection and expansion.
		for len(path) < 3*p.Size*p.Size && passCount < 2 {
			current := path[len(path)-1]
			if current.Children == nil {
				if current.Visits >= ExpandVisits {
					current.expand(&work, rng)
				} else {
					break
				}
			}
			if len(current.Children) == 0 {
				break
			}

			ch := current.choose()
			mover := work.ToPlay
			if !work.Play(ch.Move) {
				panic("tree contains illegal move")
			}
			moves = append(moves, amafMove{Point: ch.Move, Side: mover})
			if ch.Move == Pass {
				passCount++
			} else {
				passCount = 0
			}
			path = append(path, ch)
			if ch.Visits == 0 {
				break
			}
		}

		// Simulation. Playout appends to the same chronological move list.
		score := playoutWithStats(&work, rng, &moves, statistics, passCount)
		statistics.Simulations++

		// first[point] stores the color of the earliest move at that point
		// in the current suffix. Empty means the point has not been played.
		// Traverse backward so earlier moves overwrite later occurrences.
		var first [BoardSize]uint8
		treeMoves := len(path) - 1
		for j := len(moves) - 1; j >= treeMoves; j-- {
			move := moves[j]
			if move.Point != Pass {
				first[move.Point] = move.Side
			}
		}

		for k := len(path) - 1; k >= 0; k-- {
			if k < treeMoves {
				move := moves[k]
				if move.Point != Pass {
					first[move.Point] = move.Side
				}
			}

			nd := path[k]
			nd.Visits++
			previousMover := Other(p.ToPlay)
			if k%2 == 1 {
				previousMover = p.ToPlay
			}
			success := (score > 0 && previousMover == Black) ||
				(score < 0 && previousMover == White)
			if success {
				nd.Wins++
			} else if score == 0 {
				nd.Wins += 0.5
			}

			if nd.Children != nil {
				side := p.ToPlay
				if k%2 == 1 {
					side = Other(side)
				}
				good := (score > 0 && side == Black) ||
					(score < 0 && side == White)
				for _, ch := range nd.Children {
					if ch.Move == Pass {
						continue
					}
					if first[ch.Move] != side {
						continue
					}
					ch.AmafVisits++
					if good {
						ch.AmafWins++
					} else if score == 0 {
						ch.AmafWins += 0.5
					}
				}
			}
		}
		// Refresh the final root priors only after backing up this simulation.
		criticality.update(root)
		if report && (i+1)%SearchReport == 0 {
			reportSearch(root, i+1)
		}
		completed := i + 1
		if earlyStop && completed >= simulations/2 && completed%EarlySearchInterval == 0 && completed < simulations && root.visitLeadDecisive(simulations-completed) {
			statistics.EarlyStopped = true
			if report {
				fmt.Fprintf(os.Stderr, "info early stop %d/%d simulations\n", completed, simulations)
			}
			break
		}
	}
	if timed && report {
		fmt.Fprintf(os.Stderr, "info time stop %d simulations\n", root.Visits)
		if root.Visits > 0 {
			reportSearch(root, root.Visits)
		}
	}
	// Root expansion may have consumed the entire time budget.
	if root.Visits == 0 {
		return root.choose().Move, root
	}

	ch := root.best()
	if ch == nil {
		return Pass, root
	}
	return ch.Move, root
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

// Sets default random seed (useful for reproducible tests)
func DefaultSeed() int64 { return time.Now().UnixNano() }

