package board

	var useMercyBreak         = true
	var mercyLimit            = 75.0 // fixed threshold, capture balance minus komi

func (p *Position) CaptureScore() float64 {
	return float64(p.Captures[1]-p.Captures[0]) - p.Komi
}

// mercyScore is Black-relative; capture balance is a heuristic, not area score.
func (p *Position) MercyScore() (float64, bool) {
	score := p.CaptureScore()
	return score, useMercyBreak && (score > mercyLimit || score < -mercyLimit)
}

func (p *Position) Score() int {
	// Hobot-C's approximate final playout scoring: stones plus eye-like empties.
	score := 0
	p.Points(func(pt int) {
		v := p.Color[pt]
		if v == Empty {
			v = p.Eyeish(pt)
		}
		if v == Black {
			score++
		} else if v == White {
			score--
		}
	})
	return score
}

// AreaScore calculates Chinese-style area scoring: stones plus empty regions
// entirely bordered by one color. Positive means Black leads.
// Unlike the fast playout approximation in Score, this counts whole territories.
func (p *Position) AreaScore() float64 {
	score := 0
	var visited [BoardSize]bool
	var queue [BoardSize]int
	p.Points(func(pt int) {
		switch p.Color[pt] {
		case Black:
			score++
		case White:
			score--
		case Empty:
			if visited[pt] {
				return
			}
			head, tail := 0, 1
			queue[0] = pt
			visited[pt] = true
			border := uint8(0)
			for head < tail {
				q := queue[head]
				head++
				for _, d := range Offsets {
					n := q + d
					switch p.Color[n] {
					case Black:
						border |= 1
					case White:
						border |= 2
					case Empty:
						if !visited[n] {
							visited[n] = true
							queue[tail] = n
							tail++
						}
					}
				}
			}
			if border == 1 {
				score += tail
			}
			if border == 2 {
				score -= tail
			}
		}
	})
	return float64(score) - p.Komi
}