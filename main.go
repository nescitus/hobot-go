package main

import (
	"bufio"
	"fmt"
	. "hobot-go/board"
	. "hobot-go/patterns"
	"hobot-go/search"
	"io"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"time"
)

// Minimal GTP console with optional fuseki book. No SGF or handicap commands.
type Engine struct {
	Pos           Position
	History       []int
	Book          *FusekiBook
	BookRNG       *rand.Rand
	Sims          int
	Clock         TimeControl
	LastRoot      *search.Node
	LastSearchPos Position
	LastMove      int
	HasLastSearch bool
}

func NewEngine() *Engine {
	e := &Engine{
		Pos:     NewPosition(19),
		Sims:    5000,
		BookRNG: rand.New(rand.NewSource(search.DefaultSeed())),
	}
	book, err := LoadFusekiBook("fuseki.txt", 19)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Fuseki book disabled: %v\n", err)
	} else {
		e.Book = book
		fmt.Fprintf(os.Stderr, "Loaded %d fuseki lines\n", book.Lines())
	}
	return e
}

func (e *Engine) command(cmd string, args []string) (string, bool, error) {
	switch cmd {
	case "protocol_version":
		return "2", false, nil
	case "name":
		return "Hobot-Go", false, nil
	case "version":
		return "1.00", false, nil
	case "list_commands":
		return strings.Join(commands, "\n"), false, nil
	case "known_command":
		if len(args) < 1 {
			return "", false, fmt.Errorf("missing command")
		}
		for _, c := range commands {
			if c == args[0] {
				return "true", false, nil
			}
		}
		return "false", false, nil
	case "quit":
		return "", true, nil
	case "boardsize":
		if len(args) < 1 {
			return "", false, fmt.Errorf("missing board size")
		}
		n, err := strconv.Atoi(args[0])
		if err != nil || n < 2 || n > N {
			return "", false, fmt.Errorf("unsupported board size")
		}
		komi := e.Pos.Komi
		e.Pos = NewPosition(n)
		e.Pos.Komi = komi
		e.History = e.History[:0]
		e.LastRoot, e.HasLastSearch = nil, false
		e.Clock.reset()
		return "", false, nil
	case "clear_board":
		komi := e.Pos.Komi
		e.Pos = NewPosition(e.Pos.Size)
		e.Pos.Komi = komi
		e.History = e.History[:0]
		e.LastRoot, e.HasLastSearch = nil, false
		e.Clock.reset()
		return "", false, nil
	case "komi":
		if len(args) < 1 {
			return "", false, fmt.Errorf("missing komi")
		}
		value, err := strconv.ParseFloat(args[0], 64)
		if err != nil {
			return "", false, fmt.Errorf("invalid komi")
		}
		e.Pos.Komi = value
		e.LastRoot, e.HasLastSearch = nil, false
		return "", false, nil
	case "final_score":
		score := e.Pos.AreaScore()
		if score > 0 {
			return fmt.Sprintf("B+%g", score), false, nil
		}
		if score < 0 {
			return fmt.Sprintf("W+%g", -score), false, nil
		}
		return "0", false, nil
	case "play":
		if len(args) < 2 {
			return "", false, fmt.Errorf("usage: play color vertex")
		}
		color := parseColor(args[0])
		if color == 0 {
			return "", false, fmt.Errorf("invalid color")
		}
		pt, err := VertexFromString(args[1], e.Pos.Size)
		if err != nil {
			return "", false, err
		}
		if e.Pos.ToPlay != color {
			return "", false, fmt.Errorf("wrong player to move")
		}
		if !e.Pos.IsLegal(pt) && pt != Pass {
			return "", false, fmt.Errorf("illegal move")
		}
		if !e.Pos.Play(pt) {
			return "", false, fmt.Errorf("illegal move")
		}
		e.History = append(e.History, pt)
		return "", false, nil
	case "time_settings", "kgs-time_settings":
		return "", false, e.Clock.configure(cmd, args)
	case "time_left":
		return "", false, e.Clock.update(args)
	case "genmove":
		if len(args) < 1 {
			return "", false, fmt.Errorf("missing color")
		}
		color := parseColor(args[0])
		if color == 0 {
			return "", false, fmt.Errorf("invalid color")
		}
		if e.Pos.ToPlay != color {
			return "", false, fmt.Errorf("wrong player to move")
		}
		before := e.Pos
		var pt int
		var root *search.Node
		started := time.Now()
		// Book moves bypass MCTS, but are otherwise ordinary game moves.
		if bookMove := e.Book.Pick(&e.Pos, e.History, e.BookRNG); bookMove != Pass {
			if !e.Pos.Play(bookMove) {
				return "", false, fmt.Errorf("book returned illegal move")
			}
			e.History = append(e.History, bookMove)
			e.Clock.consume(color, time.Since(started))
			e.LastRoot = nil
			e.HasLastSearch = false
			fmt.Fprintf(os.Stderr, "info book move %s\n", CoordToString(bookMove))
			return CoordToString(bookMove), false, nil
		}
		if e.Clock.Mode != TimeNone {
			budget := e.Clock.budget(color, e.Pos.Size, e.Pos.Moves)
			fmt.Fprintf(os.Stderr, "info time budget %.3f s\n", budget.Seconds())
			pt, root = search.SearchTimed(e.Pos, started.Add(budget), search.DefaultSeed())
		} else {
			pt, root = search.Search(e.Pos, e.Sims, search.DefaultSeed())
		}

		if root.ShouldResign(pt) {
			e.Clock.consume(color, time.Since(started))
			e.LastRoot = root
			e.LastSearchPos = before
			e.LastMove = pt
			e.HasLastSearch = true

			fmt.Fprintln(os.Stderr, "info resign: win rate below 20%")
			return "resign", false, nil
		}

		if !e.Pos.Play(pt) {
			return "", false, fmt.Errorf("search returned illegal move")
		}

		e.History = append(e.History, pt)
		e.Clock.consume(color, time.Since(started))
		e.LastRoot = root
		e.LastSearchPos = before
		e.LastMove = pt
		e.HasLastSearch = true

		return CoordToString(pt), false, nil

	case "speed_test":
		if len(args) != 0 {
			return "", false, fmt.Errorf("usage: speed_test")
		}
		const simulations = 10000
		const seed int64 = 1
		start := time.Now()
		pt, root := search.SearchMute(e.Pos, simulations, seed, false)
		elapsed := time.Since(start)
		return fmt.Sprintf("\nBoard: %dx%d, move %d\nSeed: %d\nSimulations: %d\nTime: %.3f s\nSimulations/s: %.1f\nBest move: %s",
			e.Pos.Size, e.Pos.Size, e.Pos.Moves+1, seed, root.Visits,
			elapsed.Seconds(), float64(root.Visits)/elapsed.Seconds(), CoordToString(pt)) + "\n" + root.Stats.Summary(), false, nil

	case "diagnose_territory":
		if e.LastRoot == nil {
			return "", false, fmt.Errorf("no search results available")
		}

		gfx := e.LastRoot.Stats.TerritoryGFX(&e.LastSearchPos)

		fmt.Fprintln(os.Stderr, "gogui-gfx:")
		fmt.Fprintln(os.Stderr, "CLEAR")
		fmt.Fprintln(os.Stderr, gfx)
		fmt.Fprintln(os.Stderr)

		return "", false, nil

	case "diagnose_criticality":
		if e.LastRoot == nil {
			return "", false, fmt.Errorf("no search results available")
		}

		gfx := e.LastRoot.Stats.CriticalityGFX(&e.LastSearchPos)

		fmt.Fprintln(os.Stderr, "gogui-gfx:")
		fmt.Fprintln(os.Stderr, "CLEAR")
		fmt.Fprintln(os.Stderr, gfx)
		fmt.Fprintln(os.Stderr)

		return "", false, nil

	case "diagnose_ownership":
		if e.LastRoot == nil {
			return "", false, fmt.Errorf("no search results available")
		}
		return "\n" + e.LastRoot.Stats.Diagram(&e.LastSearchPos), false, nil
	case "diagnose_stats":
		if e.LastRoot == nil {
			return "", false, fmt.Errorf("no search results available")
		}
		return "\n" + e.LastRoot.Stats.Summary(), false, nil

	case "draw_pattern":
		if len(args) != 2 {
			return "", false, fmt.Errorf("usage: draw_pattern size vertex")
		}
		size, err := strconv.Atoi(args[0])
		if err != nil {
			return "", false, fmt.Errorf("invalid pattern size %q", args[0])
		}
		pt, err := VertexFromString(args[1], e.Pos.Size)
		if err != nil || pt == Pass || !e.Pos.Valid(pt) {
			return "", false, fmt.Errorf("invalid pattern coordinate %q", args[1])
		}
		drawing, err := DrawPattern(&e.Pos, size, pt)
		if err != nil {
			return "", false, err
		}
		return "\n" + drawing, false, nil

	case "pattern":
		if len(args) != 1 {
			return "", false, fmt.Errorf("usage: pattern vertex")
		}
		pt, err := VertexFromString(args[0], e.Pos.Size)
		if err != nil || pt == Pass || !e.Pos.Valid(pt) {
			return "", false, fmt.Errorf("invalid pattern coordinate %q", args[0])
		}
		return "\n" + DiagnosePattern(HobotPatterns, &e.Pos, pt), false, nil
	case "diagnose_visits":
		if e.LastRoot == nil {
			return "", false, fmt.Errorf("no search results available")
		}
		return "\n" + search.DiagnoseVisits(e.LastRoot), false, nil

	case "showboard":
		return "\n" + e.Pos.String(), false, nil
	case "set_sims":
		if len(args) < 1 {
			return "", false, fmt.Errorf("missing sims")
		}
		n, err := strconv.Atoi(args[0])
		if err != nil || n < 0 {
			return "", false, fmt.Errorf("invalid sims")
		}
		e.Sims = n
		e.Clock = TimeControl{}
		return "", false, nil
	default:
		return "", false, fmt.Errorf("unknown command")
	}
}

var commands = []string{"protocol_version", "name", "version", "list_commands", "known_command", "quit", "boardsize", "clear_board", "komi", "final_score", "play", "genmove", "showboard",
	"diagnose_visits", "diagnose_territory", "diagnose_criticality", "pattern", "draw_pattern", "speed_test", "diagnose_ownership", "diagnose_stats", "set_sims", "time_settings", "time_left", "kgs-time_settings", }

func parseColor(s string) uint8 {
	switch strings.ToLower(s) {
	case "b", "black":
		return Black
	case "w", "white":
		return White
	}
	return 0
}
func RunGTP(r io.Reader, w io.Writer) {
	e := NewEngine()
	scanner := bufio.NewScanner(r)
	out := bufio.NewWriter(w)
	defer out.Flush()
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		id := ""
		if len(f) > 0 {
			if _, err := strconv.Atoi(f[0]); err == nil {
				id = f[0]
				f = f[1:]
			}
		}
		if len(f) == 0 {
			continue
		}
		answer, quit, err := e.command(strings.ToLower(f[0]), f[1:])
		if err != nil {
			fmt.Fprintf(out, "?%s %s\n\n", id, err)
		} else {
			fmt.Fprintf(out, "=%s %s\n\n", id, answer)
		}
		out.Flush()
		if quit {
			return
		}
	}
}
func main() {

	// Load spatial patterns in order of preference:
	// 1. Explicit environment variable overrides.
	// 2. Full pattern database in the patterns directory.
	// 3. Small handcrafted database in the working directory.
	prob := os.Getenv("HOBOT_PATTERNS_PROB")
	spat := os.Getenv("HOBOT_PATTERNS_SPAT")

	if prob == "" && spat == "" {
		prob = "patterns/patterns.prob"
		spat = "patterns/patterns.spat"

		_, probErr := os.Stat(prob)
		_, spatErr := os.Stat(spat)

		// If the full database is absent or incomplete,
		// fall back to the bundled handcrafted patterns.
		if os.IsNotExist(probErr) || os.IsNotExist(spatErr) {
			prob = "patterns1.prob"
			spat = "patterns1.spat"
		}
	} else {
		// Preserve the original environment override semantics.
		if prob == "" {
			prob = "patterns/patterns.prob"
		}
		if spat == "" {
			spat = "patterns/patterns.spat"
		}
	}

	if err := ActivateLargePatterns(prob, spat); err != nil {
		fmt.Fprintln(os.Stderr, "large patterns disabled:", err)
	} else {
		fmt.Fprintf(os.Stderr,
			"Loaded %d spatial patterns (%d distinct symmetries) from %s\n",
			HobotPatterns.Count,
			len(HobotPatterns.Entries),
			prob,
		)
	}

	RunGTP(os.Stdin, os.Stdout)
}
