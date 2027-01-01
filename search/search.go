package search

import (
	"fmt"
	. "hobot-go/board"
	. "hobot-go/params"
	"math/rand"
	"os"
	"time"
)

// Data for "all moves as first" (AMAF) heuristics.
type amafMove struct {
	Point int
	Side  uint8
}

// ProgressReporter receives the current root and the original search position.
// It runs synchronously at report intervals, after simulation backup.
// The callback must treat both arguments as read-only.
type ProgressReporter func(root *Node, p *Position)

// SearchWithProgress performs a normal fixed-simulation search with optional live reporting.
func SearchWithProgress(p Position, simulations int, seed int64, progress ProgressReporter) (int, *Node) {
	return searchWithDeadline(p, simulations, seed, true, UseEarlySearchStop, time.Time{}, progress)
}

// SearchTimedWithProgress performs a timed search with optional live reporting.
func SearchTimedWithProgress(p Position, deadline time.Time, seed int64, progress ProgressReporter) (int, *Node) {
	return searchWithDeadline(p, 0, seed, true, false, deadline, progress)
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
	return searchWithDeadline(p, simulations, seed, report, earlyStop, time.Time{}, nil)
}

// SearchTimed searches until the deadline, without a simulation limit or early stopping.
func SearchTimed(p Position, deadline time.Time, seed int64) (int, *Node) {
	return searchWithDeadline(p, 0, seed, true, false, deadline, nil)
}

func searchWithDeadline(p Position, simulations int, seed int64, report, earlyStop bool, deadline time.Time, progress ProgressReporter) (int, *Node) {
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

	if SearchThreads > 1 {
		parallelSearch(root, &p, rng, simulations, report, earlyStop,
			deadline, progress, &criticality, SearchThreads)
	} else {
		for i := 0; timed || i < simulations; i++ {
			if timed && !time.Now().Before(deadline) {
				break
			}
			work := p
			path, moves, passCount := descend(root, &work, rng,
				make([]*Node, 0, 64),
				make([]amafMove, 0, 3*p.Size*p.Size))

			// Simulation. Playout appends to the same chronological move list.
			score := playoutWithStats(&work, rng, &moves, statistics, passCount)
			statistics.Simulations++

			backupSimulation(path, moves, score, p.ToPlay)
			// Refresh the final root priors only after backing up this simulation.
			criticality.update(root)
			if report && (i+1)%SearchReport == 0 {
				reportSearch(root, i+1)
				if progress != nil {
					progress(root, &p)
				}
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
	}
	// Publish the final map if the search ended between report intervals.
	if report && progress != nil && root.Visits > 0 && root.Visits%SearchReport != 0 {
		progress(root, &p)
	}

	if report {
		if timed {
			fmt.Fprintf(os.Stderr, "info time stop %d simulations\n", root.Visits)
			if root.Visits > 0 {
				reportSearch(root, root.Visits)
			}
		}
		if root.Visits > 0 {
			reportPV(root)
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

// Sets default random seed (useful for reproducible tests)
func DefaultSeed() int64 { return time.Now().UnixNano() }

// descend owns all tree selection and expansion. Only the search coordinator
// calls it. The scratch position is advanced to the chosen leaf.
func descend(root *Node, work *Position, rng *rand.Rand,
	path []*Node, moves []amafMove) ([]*Node, []amafMove, int) {
	path = append(path, root)
	passCount := 0
	if work.Last == Pass && work.Moves > 0 {
		passCount = 1
		if work.Moves > 1 && work.Last2 == Pass {
			passCount = 2
		}
	}

	// Selection and expansion.
	for len(path) < 3*work.Size*work.Size && passCount < 2 {
		current := path[len(path)-1]
		if current.Children == nil {
			if current.Visits >= ExpandVisits {
				current.expand(work, rng)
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

	return path, moves, passCount
}

// backupSimulation uses completed rollout results only, including AMAF.
// Both the serial and parallel search use the same backpropagation.
func backupSimulation(path []*Node, moves []amafMove, score float64, rootSide uint8) {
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
		previousMover := Other(rootSide)
		if k%2 == 1 {
			previousMover = rootSide
		}
		success := (score > 0 && previousMover == Black) ||
			(score < 0 && previousMover == White)
		if success {
			nd.Wins++
		} else if score == 0 {
			nd.Wins += 0.5
		}

		if nd.Children != nil {
			side := rootSide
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
}
