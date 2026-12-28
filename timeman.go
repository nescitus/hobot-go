package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type TimeMode int

const (
	TimeNone TimeMode = iota
	TimeAbsolute
	TimeCanadian
	TimeJapanese
)

type PlayerClock struct {
	Remaining time.Duration
	Count     int // stones (Canadian) or periods (Japanese); zero in main time
	Expired   bool
}

type TimeControl struct {
	Mode           TimeMode
	Main, Overtime time.Duration
	Count          int
	players        [2]PlayerClock
}

func (t *TimeControl) reset() {
	for i := range t.players {
		t.players[i] = PlayerClock{Remaining: t.Main}
		if t.Main == 0 && (t.Mode == TimeCanadian || t.Mode == TimeJapanese) {
			t.players[i] = PlayerClock{Remaining: t.Overtime, Count: t.Count}
		}
	}
}

func seconds(s string) (time.Duration, error) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1e9 {
		return 0, fmt.Errorf("invalid time %q", s)
	}
	return time.Duration(v * float64(time.Second)), nil
}
func clockCount(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid clock count %q", s)
	}
	return n, nil
}

// Configure atomically: invalid input leaves the previous clock untouched.
func (t *TimeControl) configure(cmd string, args []string) error {
	var next TimeControl
	if cmd == "time_settings" {
		if len(args) != 3 {
			return fmt.Errorf("usage: time_settings main overtime stones")
		}
		main, err := seconds(args[0])
		if err != nil {
			return err
		}
		overtime, err := seconds(args[1])
		if err != nil {
			return err
		}
		count, err := clockCount(args[2])
		if err != nil {
			return err
		}
		next.Main, next.Overtime, next.Count = main, overtime, count
		// Standard GTP: positive overtime with zero stones means unlimited time.
		switch {
		case overtime > 0 && count == 0:
			next.Mode = TimeNone
		case overtime > 0 && count > 0:
			next.Mode = TimeCanadian
		case main > 0:
			next.Mode = TimeAbsolute
		default:
			next.Mode = TimeNone
		}
	} else {
		if len(args) == 0 {
			return fmt.Errorf("missing timing system")
		}
		switch strings.ToLower(args[0]) {
		case "none":
			if len(args) != 1 {
				return fmt.Errorf("usage: kgs-time_settings none")
			}
		case "absolute":
			if len(args) != 2 {
				return fmt.Errorf("usage: kgs-time_settings absolute main")
			}
			main, err := seconds(args[1])
			if err != nil {
				return err
			}
			next.Mode = TimeAbsolute
			next.Main = main
		case "canadian", "byoyomi":
			if len(args) != 4 {
				return fmt.Errorf("usage: kgs-time_settings canadian|byoyomi main overtime count")
			}
			main, err := seconds(args[1])
			if err != nil {
				return err
			}
			overtime, err := seconds(args[2])
			if err != nil {
				return err
			}
			count, err := clockCount(args[3])
			if err != nil {
				return err
			}
			if overtime <= 0 || count <= 0 {
				return fmt.Errorf("overtime and count must be positive")
			}
			next.Mode = TimeCanadian
			if strings.EqualFold(args[0], "byoyomi") {
				next.Mode = TimeJapanese
			}
			next.Main, next.Overtime, next.Count = main, overtime, count
		default:
			return fmt.Errorf("unsupported timing system")
		}
	}
	next.reset()
	*t = next
	return nil
}

// Controller updates override local clock estimates. In Japanese overtime
// KGS sends periods remaining in the standard stones field.
func (t *TimeControl) update(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("usage: time_left color seconds stones")
	}
	color := parseColor(args[0])
	if color == 0 {
		return fmt.Errorf("invalid color")
	}
	remaining, err := seconds(args[1])
	if err != nil {
		return err
	}
	count, err := clockCount(args[2])
	if err != nil {
		return err
	}
	t.players[color&1] = PlayerClock{Remaining: remaining, Count: count}
	return nil
}

// Conservative allocation. Reserve 10%, with up to 250 ms extra for GTP
// overhead and the last complete simulation. Main time uses a crude game-length estimate.
func (t *TimeControl) budget(color uint8, size, moves int) time.Duration {
	c := t.players[color&1]
	if c.Expired {
		return 0
	}
	var share time.Duration
	if c.Count > 0 && t.Mode == TimeCanadian {
		share = c.Remaining / time.Duration(c.Count)
	} else if c.Count > 0 && t.Mode == TimeJapanese {
		share = c.Remaining
		if share > t.Overtime {
			share = t.Overtime
		}
	} else {
		left := (size*size - moves) / 2
		floor := size
		if floor < 5 {
			floor = 5
		}
		if left < floor {
			left = floor
		}
		share = c.Remaining / time.Duration(left)
		// In games with overtime, use main time to increase the normal
		// overtime-sized search budget rather than merely replacing it.
		// Allocate the extra time over a shorter horizon so that main
		// time makes a meaningful difference during the opening and
		// early middlegame. This is intentionally a front-loaded policy.
		if t.Mode == TimeCanadian || t.Mode == TimeJapanese {
			const mainTimeHorizon = 30
			if left > mainTimeHorizon {
				left = mainTimeHorizon
			}
			share = c.Remaining / time.Duration(left)
			overtimeShare := t.Overtime
			if t.Mode == TimeCanadian {
				overtimeShare /= time.Duration(t.Count)
			}
			share += overtimeShare
		}
	}
	reserve := share / 10
	extra := share / 10
	if extra > 250*time.Millisecond {
		extra = 250 * time.Millisecond
	}
	result := share - reserve - extra
	if result < 0 {
		return 0
	}
	return result
}

// Maintain a local estimate for controllers that omit some time_left updates.
// Only genmove time is measured here; the GUI remains the clock authority.
func (t *TimeControl) consume(color uint8, elapsed time.Duration) {
	if t.Mode == TimeNone {
		return
	}
	c := &t.players[color&1]
	if c.Expired {
		return
	}
	if t.Mode == TimeAbsolute {
		c.Remaining -= elapsed
		if c.Remaining < 0 {
			c.Remaining = 0
		}
		return
	}
	if c.Count == 0 {
		if elapsed < c.Remaining {
			c.Remaining -= elapsed
			return
		}
		elapsed -= c.Remaining
		c.Remaining = t.Overtime
		c.Count = t.Count
	}
	if t.Mode == TimeCanadian {
		c.Remaining -= elapsed
		if c.Remaining <= 0 {
			c.Remaining = 0
			c.Expired = true
			return
		}
		c.Count--
		if c.Count == 0 {
			c.Remaining = t.Overtime
			c.Count = t.Count
		}
		return
	}
	// Lose a period only if its time was exhausted. A completed move resets
	// the surviving period, never intentionally spending additional periods.
	if elapsed >= c.Remaining {
		elapsed -= c.Remaining
		c.Count--
		if c.Count > 0 {
			lost := elapsed / t.Overtime
			if lost >= time.Duration(c.Count) {
				c.Count = 0
			} else {
				c.Count -= int(lost)
			}
		}
	}
	if c.Count == 0 {
		c.Expired = true
		c.Remaining = 0
	} else {
		c.Remaining = t.Overtime
	}
}
