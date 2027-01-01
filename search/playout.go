package search

import (
	. "hobot-go/board"
	"math/rand"
)

// The playout policy consists of an ordered sequence of move
// generators, combining tactical knowledge, local patterns,
// nakade recognition and random exploration.
//
// Each generator proposes candidates to an acceptance callback
// owned by genPlayoutMove. A generator returns Pass
// if none of its candidates is accepted.

const (
	ProbKoCapture 				 = 0.90
	ProbCapture                  = 0.90
	ProbAtari                    = 0.50
	ProbThreeLibThreat           = 0.125
	ProbPat29                     = 0.75
	ProbPat3                     = 0.95
	ProbNakade                   = 0.50
	ProbSuggestedSelfAtariReject = 0.90
	ProbRandomSelfAtariReject    = 0.50
)

// localHeuristicPoints returns at most 36 distinct intersections from the
// last four 3x3 neighborhoods, most recent first. Randomization is unchanged.
func localHeuristicPoints(p *Position, rng *rand.Rand) []int {
	lasts := [4]int{p.Last, p.Last2, p.Last3, p.Last4}
	var seen [BoardSize]bool
	points := make([]int, 0, 36)
	for _, last := range lasts {
		if last == Pass || !p.Valid(last) {
			continue
		}
		var nearby [9]int
		count := 0
		row, col := last/W, last%W
		for dr := -1; dr <= 1; dr++ {
			for dc := -1; dc <= 1; dc++ {
				pt := last + dr*W + dc
				if pt < 0 || pt >= BoardSize || pt/W != row+dr || pt%W != col+dc || !p.Valid(pt) {
					continue
				}
				nearby[count] = pt
				count++
			}
		}
		rng.Shuffle(count, func(i, j int) { nearby[i], nearby[j] = nearby[j], nearby[i] })
		for i := 0; i < count; i++ {
			pt := nearby[i]
			if !seen[pt] {
				seen[pt] = true
				points = append(points, pt)
			}
		}
	}
	return points
}

// suggestedMoveOK retains the original probabilistic self-atari filter.
// It does not mutate p. If after is non-nil, the candidate has
// already been played on that position by its generator.
func suggestedMoveOK(p, work, after *Position, pt int, rng *rand.Rand, rejectProbability float64) bool {
	if !p.IsLegal(pt) {
		return false
	}

	if rng.Float64() >= rejectProbability {
		return true
	}

	if after == nil {
		work.CopyTacticalFrom(p)
		if !work.PlayFast(pt) {
			return false
		}
		after = work
	}

	// FixAtari reads board and liberty data, not cached 3x3 patterns.
	// A position prepared by PlayFast is sufficient here.
	return len(after.FixAtari(pt, true, true, true).Moves) == 0
}

// generateKoCapture looks for a legal ko capture among
// recently played enemy stones.
//
// Last3 is particularly important: after a ko capture,
// a ko threat and its answer, the recapture becomes legal.
func generateKoCapture(p, work *Position, rng *rand.Rand) int {
	enemy := Other(p.ToPlay)

	for _, pt := range [2]int{p.Last3, p.Last} {
		if pt == Pass || !p.Valid(pt) || p.Color[pt] != enemy {
			continue
		}

		b := p.Block[pt]

		// A ko capture must take a single stone in atari.
		if b == 0 || p.BSize[b] != 1 || p.NLibs[b] != 1 {
			continue
		}

		move := p.FirstLiberty(b)

		if move == Pass || !p.IsLegal(move) {
			continue
		}

		// A genuine ko capture cannot have empty or
		// friendly orthogonal neighbours before capture.
		possible := true

		for _, d := range Offsets {
			c := p.Color[move+d]

			if c == Empty || c == p.ToPlay {
				possible = false
				break
			}
		}

		if !possible {
			continue
		}

		// Reuse the board's exact ko recognition.
		work.CopyTacticalFrom(p)

		if !work.PlayFast(move) || work.Ko != pt {
			continue
		}

		if rng.Float64() < ProbKoCapture {
			return move
		}

		return Pass
	}

	return Pass
}

// generateTactical tries local captures, escapes and restricted ladder attacks.
// The block and candidate order is the original randomized order.
func generateTactical(p *Position, local []int, rng *rand.Rand, accept func(int) bool) int {
	var seenBlocks [MaxBlocks]bool
	for _, pt := range local {
		b := p.Block[pt]
		if b == 0 || seenBlocks[b] {
			continue
		}
		seenBlocks[b] = true
		result := p.FixAtari(pt, false, true, true)
		rng.Shuffle(len(result.Moves), func(i, j int) {
			result.Moves[i], result.Moves[j] = result.Moves[j], result.Moves[i]
		})
		for _, move := range result.Moves {
			if accept(move) {
				return move
			}
		}
	}
	return Pass
}

// generateAtari attacks the last-played enemy group when its escape is cramped.
func generateAtari(p, work *Position, rng *rand.Rand, accept func(int, *Position) bool) int {
	if p.Last == Pass || !p.Valid(p.Last) || p.Color[p.Last] != Other(p.ToPlay) {
		return Pass
	}
	b := p.Block[p.Last]
	if b == 0 || p.NLibs[b] != 2 {
		return Pass
	}

	libs := p.GroupLiberties(b, 2)
	rng.Shuffle(len(libs), func(i, j int) { libs[i], libs[j] = libs[j], libs[i] })
	for _, move := range libs {
		if !p.IsLegal(move) {
			continue
		}
		work.CopyTacticalFrom(p)
		if !work.PlayFast(move) {
			continue
		}
		ourBlock := work.Block[move]
		if ourBlock == 0 || work.NLibs[ourBlock] <= 1 {
			continue
		}
		if work.Color[p.Last] != Other(p.ToPlay) {
			continue
		}
		enemyBlock := work.Block[p.Last]
		if enemyBlock == 0 || work.NLibs[enemyBlock] != 1 {
			continue
		}
		remaining := work.GroupLiberties(enemyBlock, 1)
		if len(remaining) != 1 {
			continue
		}
		if work.EmptyNeighborCount(remaining[0]) > 1 {
			continue
		}
		if accept(move, work) {
			return move
		}
	}
	return Pass
}

// generateThreeLibThreat is deliberately optional: a local move reducing a
// three-liberty enemy group to two, without placing our own group in atari.
func generateThreeLibThreat(p, work *Position, local []int, accept func(int, *Position) bool) int {
	for _, move := range local {
		if p.Color[move] != Empty || !p.IsLegal(move) {
			continue
		}
		candidate := false
		for _, d := range Offsets {
			pt := move + d
			if p.Color[pt] == Other(p.ToPlay) && p.NLibs[p.Block[pt]] == 3 {
				candidate = true
				break
			}
		}
		if !candidate {
			continue
		}
		work.CopyTacticalFrom(p)
		if !work.PlayFast(move) || work.NLibs[work.Block[move]] <= 1 {
			continue
		}
		for _, d := range Offsets {
			pt := move + d
			if p.Color[pt] == Other(p.ToPlay) && p.NLibs[p.Block[pt]] == 3 &&
				work.Color[pt] == Other(p.ToPlay) && work.NLibs[work.Block[pt]] == 2 {
				if accept(move, work) {
					return move
				}
				break
			}
		}
	}
	return Pass
}

// generatePat29 considers urgent local patterns in shuffled order.
func generatePat29(
	p *Position,
	local []int,
	rng *rand.Rand,
	accept func(int) bool,
) int {
	var candidates [36]int
	nc := 0

	for _, pt := range local {
		if p.Color[pt] == Empty &&
			pt != p.Ko &&
			p.Pat29(pt) &&
			p.IsLegal(pt) {

			candidates[nc] = pt
			nc++
		}
	}

	rng.Shuffle(nc, func(i, j int) {
		candidates[i], candidates[j] =
			candidates[j], candidates[i]
	})

	for i := 0; i < nc; i++ {
		if accept(candidates[i]) {
			return candidates[i]
		}
	}

	return Pass
}

// generatePat3 considers every local matching pattern in shuffled order.
func generatePat3(p *Position, local []int, rng *rand.Rand, accept func(int) bool) int {
	var candidates [36]int
	nc := 0
	for _, pt := range local {
		if p.Color[pt] == Empty && pt != p.Ko && p.Pat3(pt) && p.IsLegal(pt) {
			candidates[nc] = pt
			nc++
		}
	}
	rng.Shuffle(nc, func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	for i := 0; i < nc; i++ {
		if accept(candidates[i]) {
			return candidates[i]
		}
	}
	return Pass
}

// generateNakade proposes a vital point in an enemy-surrounded small space
// near a recent move.
func generateNakade(p *Position, local []int, accept func(int) bool) int {
	var inspected [BoardSize]bool
	for _, around := range local {
		if p.Color[around] != Empty || inspected[around] {
			continue
		}
		area, n := p.NakadeArea(around, Other(p.ToPlay))
		if n == 0 {
			continue
		}
		for i := 0; i < n; i++ {
			inspected[area[i]] = true
		}
		move := NakadeShapePoint(area, n)
		if move != Pass && p.Eye(move) != p.ToPlay &&
			accept(move) {
			return move
		}
	}
	return Pass
}

// generateRandom scans all intersections from the preselected random offset.
func generateRandom(p *Position, start int, accept func(int) bool) int {
	length := p.Size * p.Size
	for i := 0; i < length; i++ {
		ix := (start + i) % length
		pt := (N-p.Size+1+ix/p.Size)*W + 1 + ix%p.Size
		if p.Color[pt] != Empty || pt == p.Ko || p.Eye(pt) == p.ToPlay || p.RejectByHeight(pt) || !p.IsLegal(pt) {
			continue
		}
		if accept(pt) {
			return pt
		}
	}
	return Pass
}

// genPlayoutMove generates a single move that will be used
// in a playout. Moves are generated in a predefined order
// by calling subroutines.
func genPlayoutMove(p, work *Position, rng *rand.Rand) int {

	// Give legal ko captures the highest priority.
	if move := generateKoCapture(p, work, rng); move != Pass {
		return move
	}

	start := rng.Intn(p.Size * p.Size)
	local := localHeuristicPoints(p, rng)

	// Each candidate receives only one acceptance test,
	// regardless of how many heuristic generators propose it.
	var tested [BoardSize]bool

	accept := func(move int, after *Position, rejectProbability float64) bool {
		if tested[move] {
			return false
		}

		tested[move] = true
		return suggestedMoveOK(p, work, after, move, rng, rejectProbability)
	}

	// Allow random exploration to reconsider moves
	// rejected by the stricter heuristic filter.
	acceptLoose := func(move int, rejectProbability float64) bool {
		tested[move] = true
		return suggestedMoveOK(p, work, nil, move, rng, rejectProbability)
	}

	acceptSuggested := func(move int) bool {
		return accept(move, nil, ProbSuggestedSelfAtariReject)
	}

	// These generators have already simulated the candidate; avoid
	// copying and playing it again during the self-atari test.
	acceptPrepared := func(move int, after *Position) bool {
		return accept(move, after, ProbSuggestedSelfAtariReject)
	}

	acceptRandom := func(move int) bool {
		return acceptLoose(move, ProbRandomSelfAtariReject)
	}

	if rng.Float64() < ProbCapture {
		if move := generateTactical(p, local, rng, acceptSuggested); move != Pass {
			return move
		}
	}

	if rng.Float64() < ProbAtari {
		if move := generateAtari(p, work, rng, acceptPrepared); move != Pass {
			return move
		}
	}

	if rng.Float64() < ProbThreeLibThreat {
		if move := generateThreeLibThreat(p, work, local, acceptPrepared); move != Pass {
			return move
		}
	}

	if rng.Float64() < ProbNakade {
		if move := generateNakade(p, local, acceptSuggested); move != Pass {
			return move
		}
	}

	if ProbPat29 > 0 && rng.Float64() < ProbPat29 {
	if move := generatePat29(p, local, rng, acceptSuggested); move != Pass {
		return move
	}
}

	if rng.Float64() < ProbPat3 {
		if move := generatePat3(p, local, rng, acceptSuggested); move != Pass {
			return move
		}
	}

	if move := generateRandom(p, start, acceptRandom); move != Pass {
		return move
	}

	return Pass
}

// playout runs a rollout with no ownership feedback (diagnostics/tests).
func playout(p *Position, rng *rand.Rand, moves *[]amafMove) float64 {
	passes := 0
	if p.Moves > 0 && p.Last == Pass {
		passes = 1
		if p.Moves > 1 && p.Last2 == Pass {
			passes = 2
		}
	}
	return playoutWithStats(p, rng, moves, nil, passes)
}

// playoutWithStats inherits the full tree pass count, records the AMAF suffix,
// and excludes mercy and move-limit terminations from the ownership map.
func playoutWithStats(p *Position, rng *rand.Rand, moves *[]amafMove, stats *SearchStats, passes int) float64 {
	// Reuse a single scratch position throughout the rollout.
	var work Position

	for steps := 0; steps < 3*p.Size*p.Size && passes < 2; steps++ {
		c := p.ToPlay
		pt := genPlayoutMove(p, &work, rng)
		if !p.Play(pt) {
			panic("generated illegal move")
		}
		*moves = append(*moves, amafMove{Point: pt, Side: c})
		if stats != nil {
			stats.PlayoutMoves++
		}
		if pt == Pass {
			passes++
			continue
		}
		passes = 0
		if score, stop := p.MercyScore(); stop {
			if stats != nil {
				stats.MercyBreaks++
			}
			return score
		}
	}
	if stats != nil && passes < 2 {
		stats.MoveLimit++
	}
	return stats.finish(p, passes >= 2)
}
