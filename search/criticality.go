package search

import (
	"fmt"
	. "hobot-go/board"
	"math"
	"os"
	"strings"
)

// Experimental root-only ownership criticality.
// Set CriticalityWeight to zero to disable the experiment completely.
const (
	CriticalityWeight                  = 2.0
	CriticalityMinSamples              = 500
	CriticalityUpdateInterval          = 500
	CriticalityUseOwnershipUncertainty = true
)

// Criticality is the covariance of signed ownership and signed game result.
// Both variables lie in [-1, 1], so their covariance also lies in [-1, 1].
// Neutral intersections and drawn games have value zero. Reversing the
// colors changes the sign of both variables, leaving criticality unchanged.
func (s *SearchStats) Criticality(pt int) float64 {
	if s == nil || s.OwnershipSamples == 0 ||
		pt <= Pass || pt >= BoardSize {
		return 0
	}

	n := float64(s.OwnershipSamples)
	owner := float64(s.Ownership[pt]) / n
	result := float64(s.OwnershipResultSum) / n
	joint := float64(s.OwnershipResultProduct[pt]) / n

	return math.Max(-1, math.Min(1, joint-owner*result))
}

// EffectiveCriticality optionally suppresses criticality
// in regions with relatively certain ownership.
//
// Experimental: favor intersections whose ownership is
// both uncertain and correlated with the game result.
func (s *SearchStats) EffectiveCriticality(pt int) float64 {
	crit := s.Criticality(pt)

	if !CriticalityUseOwnershipUncertainty || crit == 0 {
		return crit
	}

	owner := float64(s.Ownership[pt]) /
		float64(s.OwnershipSamples)

	uncertainty := math.Max(0, 1.0-owner*owner)

	return crit * uncertainty
}

// Preserve the complete final priors produced by expansion, including
// hierarchical resets, tactical bonuses and maluses. Only the root needs
// snapshots; no additional fields are required in every search node.
type rootPriorSnapshot struct {
	child        *Node
	visits, wins float64
}

type rootCriticality struct {
	base       []rootPriorSnapshot
	nextSample int
}

func newRootCriticality(root *Node) rootCriticality {
	var c rootCriticality

	if CriticalityWeight <= 0 {
		return c
	}

	c.nextSample = CriticalityMinSamples
	c.base = make([]rootPriorSnapshot, 0, len(root.Children))

	for _, ch := range root.Children {
		if ch.Move != Pass {
			c.base = append(c.base, rootPriorSnapshot{
				child:  ch,
				visits: ch.PriorVisits,
				wins:   ch.PriorWins,
			})
		}
	}

	return c
}

// update periodically scales both virtual wins and virtual visits,
// increasing confidence in the original prior without changing
// its win fraction. Negative criticality is ignored.
//
// Each adjustment starts from the original prior,
// never from the previous adjustment.
func (c *rootCriticality) update(root *Node) {
	if CriticalityWeight <= 0 ||
		len(c.base) == 0 || root.Stats == nil {
		return
	}

	s := root.Stats

	if s.OwnershipSamples < c.nextSample {
		return
	}

	for _, b := range c.base {
		ch := b.child

		crit := math.Max(0, s.EffectiveCriticality(ch.Move))
		multiplier := 1.0 + CriticalityWeight*crit

		ch.PriorVisits = b.visits * multiplier
		ch.PriorWins = b.wins * multiplier

		s.CriticalityMultiplier[ch.Move] = multiplier
	}

	s.CriticalityAppliedSamples = s.OwnershipSamples
	c.nextSample = s.OwnershipSamples + CriticalityUpdateInterval
}

// CriticalityGFX displays criticality*ownership, as it is used
// by the engine, scaled proportionally to the highest value.
func (s *SearchStats) CriticalityGFX(p *Position) string {
	if s == nil || s.OwnershipSamples == 0 {
		return "TEXT No criticality samples available"
	}

	var values [BoardSize]float64
	maxValue := 0.0

	p.Points(func(pt int) {
		v := math.Max(0, s.EffectiveCriticality(pt))
		values[pt] = v

		if v > maxValue {
			maxValue = v
		}
	})

	scale := 1.0

	if maxValue > 0 {
		scale = 1.0 / maxValue
	}

	fmt.Fprintf(os.Stderr,
		"info criticality max %.4f display scale %.2f\n",
		maxValue, scale)

	var out strings.Builder
	out.WriteString("INFLUENCE")

	p.Points(func(pt int) {
		fmt.Fprintf(&out, " %s %.3f",
			CoordToString(pt), values[pt]*scale)
	})

	fmt.Fprintf(&out,
		"\nTEXT Effective criticality: %d samples, max %.4f, scale x%.2f",
		s.OwnershipSamples, maxValue, scale)

	return out.String()
}