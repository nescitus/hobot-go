package search

import (
	. "hobot-go/board"
	. "hobot-go/params"
	. "hobot-go/patterns"
	"math/rand"
)

// expand adds every legal non-eye move, then applies
// positional, pattern and tactical priors.
func (n *Node) expand(p *Position, rng *rand.Rand) {
	if n.Children != nil {
		return
	}

	n.Children = make([]*Node, 0, p.Size*p.Size+1)
	var byMove [BoardSize]*Node
	var cfg [BoardSize]int
	var patternScores [BoardSize]float64
	bestLocal := 0.0
	hasLocal := p.Last != Pass && p.Moves > 0

	if hasLocal {
		cfg = p.GroupCFGDistances(p.Last)
	}

	p.Points(func(pt int) {
		if p.Color[pt] != Empty || pt == p.Ko ||
			p.Eye(pt) == p.ToPlay || p.RejectByHeight(pt) ||
			!p.IsLegal(pt) {
			return
		}

		ch := newNode(pt)

		// Empty area and line height prior.
		heightVisits, heightWins := p.EmptyAreaHeightPrior(pt)
		ch.addPrior(heightVisits, heightWins)

		// Look up the pattern score and flags before awarding
		// the CFG prior.
		var flags PatternFlag
		if HobotPatterns != nil {
			patternScores[pt], flags = HobotPatterns.Extract(p, pt)
		}

		// Common fate graph prior.
		// A no-cfg pattern suppresses only this prior,
		// not geometric locality.
		if flags&PatternNoCFG == 0 && hasLocal {
			ch.addWin(CFGPrior(cfg[pt]))
		}

		// Large pattern score.
		// Only positive scores can trigger urgent-pattern suppression.
		if HobotPatterns != nil {
			prob := patternScores[pt]

			if hasLocal && LocalPattern(cfg[pt]) && prob > bestLocal {
				bestLocal = prob
			}
		}

		// Pat3 prior.
		byMove[pt] = ch
		n.Children = append(n.Children, ch)

		if p.Pat29(pt) {
			ch.addPrior(PriorPat29, PriorPat29*0.90)
		}

		if p.Pat3(pt) {
			ch.addPrior(PriorPat3, PriorPat3*0.75)
		}
	})

	// Tactical first pass: inspect each block once.
	// A proposal can be an immediate capture, a countercapture,
	// a saving extension, or a ladder attack.
	var seenBlocks [MaxBlocks]bool
	var tacticalBonus [BoardSize]float64

	p.Points(func(pt int) {
		b := p.Block[pt]
		if b == 0 || seenBlocks[b] {
			return
		}

		seenBlocks[b] = true
		result := p.FixAtari(pt, false, true, false)

		for i, move := range result.Moves {
			if move <= Pass || move >= BoardSize {
				continue
			}

			if byMove[move] == nil {
				continue
			}

			bonus := PriorCaptureMany
			if i < len(result.Sizes) && result.Sizes[i] == 1 {
				bonus = PriorCapture
			}

			// Retain the strongest tactical proposal.
			if bonus > tacticalBonus[move] {
				tacticalBonus[move] = bonus
			}
		}
	})

	// Prepare connect-and-die threats.
	threats := p.ConnectAndDieThreats()

	// Tactical second pass: reuse one scratch position
	// for all candidates.
	var work Position

	for _, ch := range n.Children {
		pt := ch.Move

		work.CopyTacticalFrom(p)

		if !work.Play(pt) {
			panic("expanded illegal move")
		}

		b := work.Block[pt]
		selfAtari := b != 0 && work.NLibs[b] == 1

		// Cached large-pattern scores.
		// Positive weights add virtual wins.
		// Negative weights add virtual losses.
		patternWeight := PatternBonus(
			patternScores[pt],
			bestLocal,
			hasLocal && LocalPattern(cfg[pt]),
		)

		largeBonus := 0.0
		largeMalus := 0.0

		if patternWeight > 0 {
			largeBonus = patternWeight
		} else {
			largeMalus = -patternWeight
		}

		ch.addPrior(largeBonus+largeMalus, largeBonus)

		// Self-atari overrides ordinary positional priors.
		// Distinguish recognized sacrifices, ambiguous self-ataris,
		// and clearly unjustified single-stone self-ataris.
		if selfAtari {
			ch.resetPrior(
				PriorEven+largeBonus+largeMalus,
				PriorEven/2+largeBonus,
			)

			if p.KillingSacrificeAfter(&work, pt) {
				// Recognized sacrificial attack.
				ch.addWin(PriorKillingSacrifice)

			} else if work.IsSnapback(pt) {
				// Snapback.
				ch.addWin(PriorSnapback)

			} else if p.SelfAtariMakesEnemyAlive(&work, pt) {
				// The bad sacrifice helps the opponent establish life.
				ch.resetPrior(PriorEven+largeMalus, PriorEven/2)
				ch.addLoss(PriorSelfAtariMakesAlive)

			} else if work.BSize[b] == 1 &&
				p.BadSingleStoneSelfAtari(&work, pt) {

				// Clearly unjustified single-stone self-atari.
				// Discard positive large-pattern weights as well.
				ch.resetPrior(PriorEven+largeMalus, PriorEven/2)
				ch.addLoss(PriorBadSingleSelfAtari)

			} else {
				// Ordinary or ambiguous self-atari.
				ch.addLoss(PriorSelfAtari)
			}

			continue
		}

		// A move allowing an opposing snapback receives
		// the same hierarchical penalty as self-atari.
		if work.LeavesInSnapback(pt) {
			ch.resetPrior(
				PriorEven+largeBonus+largeMalus,
				PriorEven/2+largeBonus,
			)
			ch.addLoss(PriorSelfAtari)
			continue
		}

		// Check whether the resulting block is tactically vulnerable.
		result := work.FixAtari(pt, true, true, false)
		vulnerable := len(result.Moves) > 0

		// Losing ladders receive the same hierarchical treatment as
		// self-atari. Discard ordinary priors, preserving the
		// signed large-pattern prior.
		if vulnerable &&
			!result.InAtari && b != 0 && work.NLibs[b] == 2 {

			ch.resetPrior(
				PriorEven+largeBonus+largeMalus+PriorLadder,
				PriorEven/2+largeBonus,
			)
			continue
		}

		// Penalize single-stone cuts that cannot withstand an atari.
		if b != 0 &&
			work.BSize[b] == 1 &&
			work.NLibs[b] == 2 &&
			work.VulnerableSingleStone(pt) {

			ch.addLoss(PriorVulnerableSingleStone)
		}

		// Separate actual captures from non-capturing
		// tactical proposals.
		captured := work.Captures[p.ToPlay&1] - p.Captures[p.ToPlay&1]
		bonus := tacticalBonus[pt]

		if captured > 0 {
			bonus = captureBonus(captured)

			if !p.CaptureUrgent(pt) {
				bonus *= NonUrgentCaptureScale
			}

			// This move might rescue a stone.
			saved := p.RelievedAtariStones(&work)

			if saved > MaxRescuedStones {
				saved = MaxRescuedStones
			}

			bonus += PriorRescuedStone * float64(saved)
		}

		ch.addWin(bonus)

		// Count distinct new ataris in the resulting position.
		count := p.CountNewAtaris(&work, pt)

		if count > 0 {
			connectAndDie := false
			unescapableAtari := false

			// Avoid reading the same enemy block more than once.
			var examined [MaxBlocks]bool

			for _, d := range Offsets {
				nb := pt + d

				// After playing pt, the opponent is the side to move.
				if work.Color[nb] != work.ToPlay {
					continue
				}

				oldBlock := p.Block[nb]
				newBlock := work.Block[nb]

				if oldBlock == 0 || newBlock == 0 {
					continue
				}

				// Only examine newly created ataris.
				if p.NLibs[oldBlock] != 2 ||
					work.NLibs[newBlock] != 1 {
					continue
				}

				if examined[newBlock] {
					continue
				}
				examined[newBlock] = true

				// Connect-and-die takes precedence because
				// following the apparent defense may lose
				// additional stones.
				if work.ConnectAndDie(nb) {
					connectAndDie = true
					break
				}

				// An extension that does not escape atari,
				// with no local countercapture available.
				//
				// Continue scanning other blocks because
				// one might suffer from connect-and-die.
				if !unescapableAtari &&
					work.UnescapableAtari(nb) {

					unescapableAtari = true
				}
			}

			// Award only the strongest atari-related prior.
			if connectAndDie {
				ch.addWin(PriorConnectAndDie)

			} else if unescapableAtari {
				ch.addWin(PriorUnescapableAtari)

			} else if count == 1 &&
				p.FailedLadderAttack(&work, pt) {

				ch.addLoss(PriorFailedLadderAttack)

			} else {
				bonus := PriorAtari

				// Double atari.
				if count > 1 {
					bonus = PriorDoubleAtari

				// Atari + move reducing opponent to two liberties.
				} else if p.CreatesCompoundThreat(&work, pt) {
					bonus = PriorDoubleAtari * 0.5
				}

				ch.addPrior(bonus, bonus*0.7)
			}
		}

		// Nets need not create an atari.
		// Basic nets take precedence over loose nets,
		// followed by the weaker geometric edge-threat heuristic.
		// These bonuses are mutually exclusive.
		if caught := p.CreatedNet(&work, pt); caught > 0 {
			ch.addWin(PriorNet)

		} else if caught := p.CreatedLooseNet(&work, pt); caught > 0 {
			ch.addWin(PriorLooseNet)

		} else if p.CreatesEdgeTwoLibThreat(&work, pt) {
			ch.addWin(PriorEdgeThreat)
		}

		// Tactical penalty for other vulnerable blocks.
		// Reuse the result of the earlier tactical reading.
		if vulnerable {
			ch.addLoss(PriorSelfAtari)
		}

		// Tactical bonus for connecting a low-liberties block
		// to a safer block.
		saved := p.StabilizedStones(&work, pt)

		if saved > MaxStabilizedStones {
			saved = MaxStabilizedStones
		}

		// Reward remote connections that prevent connect-and-die.
		if len(threats) > 0 && !vulnerable {
			rescued := p.DefensiveConnection(&work, pt, threats)

			if rescued > 0 {
				ch.addWin(PriorDefensiveConnection)
			}
		}

		// Reward connecting a weak block to a stronger one.
		connectionBonus := PriorStabilizedStone * float64(saved)
		ch.addWin(connectionBonus)
	}

	// Keep pass available.
	n.Children = append(n.Children, newNode(Pass))

	rng.Shuffle(len(n.Children), func(i, j int) {
		n.Children[i], n.Children[j] = n.Children[j], n.Children[i]
	})
}