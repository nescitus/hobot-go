package search

import (
	"fmt"
	. "hobot-go/board"
	"strings"
)

// SearchStats belongs to one root search, never to the engine globally.
// Ownership samples are from two-pass completions only (not mercy or move cap).
type SearchStats struct {
	Simulations, PlayoutMoves, MercyBreaks, MoveLimit, OwnershipSamples int
	Ownership                                                           [BoardSize]int
	EarlyStopped                                                        bool

	// Signed ownership/outcome statistics from the same completed samples.
	// Black = +1, White = -1, neutral points and drawn games = 0.
	OwnershipResultSum     int
	OwnershipResultProduct [BoardSize]int

	// Most recent root adjustment (not recomputed after the search).
	CriticalityAppliedSamples int
	CriticalityMultiplier     [BoardSize]float64
}

// finish uses the same fast scoring rule as Position.Score. Ownership values
// are approximate (stones + eye-like empties), not a life/death adjudication.
func (s *SearchStats) finish(p *Position, twoPasses bool) float64 {
	if !twoPasses || s == nil {
		return float64(p.Score()) - p.Komi
	}
	s.OwnershipSamples++
	score := 0
	var owner [BoardSize]int8
	p.Points(func(pt int) {
		c := p.Color[pt]
		if c == Empty {
			c = p.Eyeish(pt)
		}
		switch c {
		case Black:
			score++
			s.Ownership[pt]++
			if CriticalityWeight > 0 {
				owner[pt] = 1
			}
		case White:
			score--
			s.Ownership[pt]--
			if CriticalityWeight > 0 {
				owner[pt] = -1
			}
		}
	})
	result := float64(score) - p.Komi

	if CriticalityWeight > 0 {
		// Record the joint expectation only after knowing the final result.
		// Draws contribute zero to both sums, but count as ownership samples.
		switch {
		case result > 0:
			s.OwnershipResultSum++
			p.Points(func(pt int) {
				s.OwnershipResultProduct[pt] += int(owner[pt])
			})
		case result < 0:
			s.OwnershipResultSum--
			p.Points(func(pt int) {
				s.OwnershipResultProduct[pt] -= int(owner[pt])
			})
		}
	}
	return result
}

func (s *SearchStats) ownership(pt int) float64 {
	if s == nil || s.OwnershipSamples == 0 {
		return 0
	}
	return float64(s.Ownership[pt]) / float64(s.OwnershipSamples)
}

func (s *SearchStats) Summary() string {
	if s == nil || s.Simulations == 0 {
		return "No simulation statistics."
	}
	return fmt.Sprintf("Mean playout moves: %.1f\nMercy breaks: %d (%.1f%%)\nMove-limit terminations: %d\nOwnership samples: %d\nEarly stop: %t",
		float64(s.PlayoutMoves)/float64(s.Simulations), s.MercyBreaks, 100*float64(s.MercyBreaks)/float64(s.Simulations), s.MoveLimit, s.OwnershipSamples, s.EarlyStopped)
}

func (s *SearchStats) Diagram(p *Position) string {
	if s == nil || s.OwnershipSamples == 0 {
		return "No completed ownership samples."
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Ownership samples: %d; Black positive, White negative (%%)\n", s.OwnershipSamples)
	for row := N - p.Size + 1; row <= N; row++ {
		fmt.Fprintf(&out, "%2d", N-row+1)
		for col := 1; col <= p.Size; col++ {
			fmt.Fprintf(&out, " %4.0f", 100*s.ownership(row*W+col))
		}
		out.WriteByte('\n')
	}
	out.WriteString("   ")
	for col := 1; col <= p.Size; col++ {
		fmt.Fprintf(&out, " %4c", "ABCDEFGHJKLMNOPQRST"[col-1])
	}
	return out.String()
}

func (s *SearchStats) TerritoryGFX(p *Position) string {
	if s == nil || s.OwnershipSamples == 0 {
		return "TEXT No ownership samples available"
	}

	var out strings.Builder
	out.WriteString("INFLUENCE")

	p.Points(func(pt int) {
		fmt.Fprintf(&out, " %s %.3f",
			CoordToString(pt), s.ownership(pt))
	})

	fmt.Fprintf(&out, "\nTEXT Ownership: %d/%d simulations",
		s.OwnershipSamples, s.Simulations)

	return out.String()
}
