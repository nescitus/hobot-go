package main

import (
	"fmt"
	. "hobot-go/board"
	"hobot-go/search"
	"strings"
)

type GFXType uint8

const (
	GFXNone GFXType = iota
	GFXVisits
	GFXTerritory
	GFXCriticality
)

func (kind GFXType) String() string {
	switch kind {
	case GFXNone:
		return "none"
	case GFXVisits:
		return "visits"
	case GFXTerritory:
		return "territory"
	case GFXCriticality:
		return "criticality"
	default:
		return "unknown"
	}
}

// renderGFX works with either a completed or ongoing search.
func renderGFX(
	root *search.Node,
	p *Position,
	kind GFXType,
) (string, error) {
	if kind == GFXNone {
		return "", nil
	}

	if root == nil {
		return "", fmt.Errorf("no search results available")
	}

	switch kind {
	case GFXVisits:
		return root.VisitsGFX(p), nil

	case GFXTerritory:
		return root.Stats.TerritoryGFX(p), nil

	case GFXCriticality:
		return root.Stats.CriticalityGFX(p), nil

	default:
		return "", fmt.Errorf("unknown GFX type")
	}
}

// Display results of the last completed search.
func (e *Engine) diagnoseGFX(kind GFXType) (string, bool, error) {
	gfx, err := renderGFX(e.LastRoot, &e.LastSearchPos, kind)
	if err != nil {
		return "", false, err
	}

	printGfx(gfx)
	return "", false, nil
}

// Configure automatic graphics during search.
func (e *Engine) setLiveGFX(args []string) (string, bool, error) {
	if len(args) == 0 {
		return e.LiveGFX.String(), false, nil
	}

	if len(args) != 1 {
		return "", false, fmt.Errorf(
			"usage: set_live_gfx none|visits|territory|criticality")
	}

	switch strings.ToLower(args[0]) {
	case "none":
		e.LiveGFX = GFXNone
		printGfx("")

	case "visits":
		e.LiveGFX = GFXVisits

	case "territory":
		e.LiveGFX = GFXTerritory

	case "criticality":
		e.LiveGFX = GFXCriticality

	default:
		return "", false, fmt.Errorf("unknown GFX mode: %s", args[0])
	}

	return "", false, nil
}

// Return an optional callback for the upcoming search.
func (e *Engine) liveGFXReporter() search.ProgressReporter {
	kind := e.LiveGFX

	if kind == GFXNone {
		return nil
	}

	return func(root *search.Node, p *Position) {
		gfx, err := renderGFX(root, p, kind)
		if err == nil {
			printGfx(gfx)
		}
	}
}