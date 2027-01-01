package search

import (
	"fmt"
	. "hobot-go/board"
	. "hobot-go/params"
	"math/rand"
	"os"
	"sync"
	"time"
)

// Each outstanding job owns its position, move history, and statistics.
// The path is retained for the coordinator and never accessed by workers.
type rolloutJob struct {
	work   Position
	path   []*Node
	moves  []amafMove
	passes int
	score  float64
	stats  SearchStats
}

// mergeRolloutStats combines only completed playout data.
// Criticality adjustments and early stopping remain coordinator-owned.
func mergeRolloutStats(dst, src *SearchStats) {
	dst.Simulations += src.Simulations
	dst.PlayoutMoves += src.PlayoutMoves
	dst.MercyBreaks += src.MercyBreaks
	dst.MoveLimit += src.MoveLimit
	dst.OwnershipSamples += src.OwnershipSamples
	dst.OwnershipResultSum += src.OwnershipResultSum
	if src.OwnershipSamples != 0 {
		for pt := range dst.Ownership {
			dst.Ownership[pt] += src.Ownership[pt]
			dst.OwnershipResultProduct[pt] += src.OwnershipResultProduct[pt]
		}
	}
}

// parallelSearch shares one tree. Only this goroutine selects, expands,
// modifies node statistics, updates criticality and reports progress.
// Workers perform independent rollouts on private positions.
func parallelSearch(root *Node, p *Position, rng *rand.Rand,
	simulations int, report, earlyStop bool, deadline time.Time,
	progress ProgressReporter, criticality *rootCriticality, threads int) {

	timed := !deadline.IsZero()
	if !timed && threads > simulations {
		threads = simulations
	}
	if threads <= 0 || (timed && !time.Now().Before(deadline)) {
		return
	}

	jobs := make(chan *rolloutJob, threads)
	results := make(chan *rolloutJob, threads)

	var workers sync.WaitGroup
	for i := 0; i < threads; i++ {
		seed := rng.Int63()
		workers.Add(1)
		go func(seed int64) {
			defer workers.Done()
			random := rand.New(rand.NewSource(seed))
			for job := range jobs {
				job.score = playoutWithStats(&job.work, random,
					&job.moves, &job.stats, job.passes)
				job.stats.Simulations++
				results <- job
			}
		}(seed)
	}

	submitted, pending := 0, 0
	stop := false
	canSubmit := func() bool {
		if stop {
			return false
		}
		if timed {
			return time.Now().Before(deadline)
		}
		return submitted < simulations
	}

	// Reuse a job only after its worker has returned it.
	submit := func(job *rolloutJob) {
		job.work = *p
		job.stats = SearchStats{}
		job.path, job.moves, job.passes = descend(root, &job.work, rng,
			job.path[:0], job.moves[:0])

		for _, nd := range job.path {
			nd.InFlight++
		}

		submitted++
		pending++
		jobs <- job
	}

	for i := 0; i < threads && canSubmit(); i++ {
		submit(&rolloutJob{
			path:  make([]*Node, 0, 64),
			moves: make([]amafMove, 0, 3*p.Size*p.Size),
		})
	}

	for pending > 0 {
		job := <-results
		pending--
		for _, nd := range job.path {
			nd.InFlight--
		}

		mergeRolloutStats(root.Stats, &job.stats)
		backupSimulation(job.path, job.moves, job.score, p.ToPlay)
		criticality.update(root)

		completed := root.Visits
		if report && completed%SearchReport == 0 {
			reportSearch(root, completed)
			if progress != nil {
				progress(root, p)
			}
		}

		// Count pending simulations among the remaining possible visits.
		// Stop only new dispatches; every submitted result is backed up.
		if !stop && earlyStop && !timed && submitted < simulations &&
			completed >= simulations/2 &&
			completed%EarlySearchInterval == 0 &&
			root.visitLeadDecisive(simulations-completed) {
			stop = true
			root.Stats.EarlyStopped = true
		}

		if canSubmit() {
			submit(job)
		}
	}

	close(jobs)
	workers.Wait()

	if report && root.Stats.EarlyStopped {
		fmt.Fprintf(os.Stderr, "info early stop %d/%d simulations\n",
			root.Visits, simulations)
	}
}
