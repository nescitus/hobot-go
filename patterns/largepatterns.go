package patterns

import (
	"bufio"
	"fmt"
	. "hobot-go/board"
	. "hobot-go/params"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var MaxPatternPoints = 141

// Large-pattern matching uses Michi-style hashed gridcular neighborhoods.
// Prefix hashes avoid per-length string allocation during tree expansion.
// Symmetries and the longest-match rule are unchanged.

var gridcularSizes = [...]int{0, 9, 13, 21, 29, 37, 49, 61, 73, 89, 105, 121, 141}

type patternOffset struct{ x, y int }

var gridcular = [...]patternOffset{
	{0, 0},
	{0, 1},
	{0, -1},
	{1, 0},
	{-1, 0},
	{1, 1},
	{-1, 1},
	{1, -1},
	{-1, -1},
	{0, 2},
	{0, -2},
	{2, 0},
	{-2, 0},
	{1, 2},
	{-1, 2},
	{1, -2},
	{-1, -2},
	{2, 1},
	{-2, 1},
	{2, -1},
	{-2, -1},
	{0, 3},
	{0, -3},
	{2, 2},
	{-2, 2},
	{2, -2},
	{-2, -2},
	{3, 0},
	{-3, 0},
	{1, 3},
	{-1, 3},
	{1, -3},
	{-1, -3},
	{3, 1},
	{-3, 1},
	{3, -1},
	{-3, -1},
	{0, 4},
	{0, -4},
	{2, 3},
	{-2, 3},
	{2, -3},
	{-2, -3},
	{3, 2},
	{-3, 2},
	{3, -2},
	{-3, -2},
	{4, 0},
	{-4, 0},
	{1, 4},
	{-1, 4},
	{1, -4},
	{-1, -4},
	{3, 3},
	{-3, 3},
	{3, -3},
	{-3, -3},
	{4, 1},
	{-4, 1},
	{4, -1},
	{-4, -1},
	{0, 5},
	{0, -5},
	{2, 4},
	{-2, 4},
	{2, -4},
	{-2, -4},
	{4, 2},
	{-4, 2},
	{4, -2},
	{-4, -2},
	{5, 0},
	{-5, 0},
	{1, 5},
	{-1, 5},
	{1, -5},
	{-1, -5},
	{3, 4},
	{-3, 4},
	{3, -4},
	{-3, -4},
	{4, 3},
	{-4, 3},
	{4, -3},
	{-4, -3},
	{5, 1},
	{-5, 1},
	{5, -1},
	{-5, -1},
	{0, 6},
	{0, -6},
	{2, 5},
	{-2, 5},
	{2, -5},
	{-2, -5},
	{4, 4},
	{-4, 4},
	{4, -4},
	{-4, -4},
	{5, 2},
	{-5, 2},
	{5, -2},
	{-5, -2},
	{6, 0},
	{-6, 0},
	{1, 6},
	{-1, 6},
	{1, -6},
	{-1, -6},
	{3, 5},
	{-3, 5},
	{3, -5},
	{-3, -5},
	{5, 3},
	{-5, 3},
	{5, -3},
	{-5, -3},
	{6, 1},
	{-6, 1},
	{6, -1},
	{-6, -1},
	{0, 7},
	{0, -7},
	{2, 6},
	{-2, 6},
	{2, -6},
	{-2, -6},
	{4, 5},
	{-4, 5},
	{4, -5},
	{-4, -5},
	{5, 4},
	{-5, 4},
	{5, -4},
	{-5, -4},
	{6, 2},
	{-6, 2},
	{6, -2},
	{-6, -2},
	{7, 0},
	{-7, 0},
}

// PatternFlag is a bit mask of directives attached to a spatial pattern.
// Zero means no directives. New flags can be combined independently.
type PatternFlag uint16

const (
	PatternNone         PatternFlag = 0
	PatternNoCFG        PatternFlag = 1 << 0
	PatternNoCorrection PatternFlag = 1 << 1
)

// parsePatternFlags accepts both space-separated and hyphenated directives.
// Only recognized tags have an effect; ordinary numeric metadata is ignored.
// Tags may be combined on the same line.
func parsePatternFlags(fields []string) PatternFlag {
	var flags PatternFlag
	for i := 0; i < len(fields); i++ {
		tag := strings.ToLower(fields[i])
		if strings.HasPrefix(tag, "#") {
			break
		}
		switch tag {
		case "no-cfg":
			flags |= PatternNoCFG
		case "no-correction":
			flags |= PatternNoCorrection
		case "no":
			if i+1 < len(fields) {
				switch strings.ToLower(fields[i+1]) {
				case "cfg":
					flags |= PatternNoCFG
					i++
				case "correction":
					flags |= PatternNoCorrection
					i++
				}
			}
		}
	}
	return flags
}

type LargePatterns struct {
	flags   map[int]PatternFlag // nonzero directives by original spatial ID
	Entries map[uint64]float64
	ids     map[uint64]int // original spatial IDs, for pattern printing
	lengths [len(gridcularSizes)]bool
	Count   int
}

// patternPrefix records a canonical (unrotated) spatial pattern and its size.
// The eight symmetries all resolve to the same retained ID in the hash tables.
type patternPrefix struct {
	id, size int
	hash     uint64
	prefixes []uint64
}

var HobotPatterns *LargePatterns

// FNV-1a supports streaming one byte at a time, so every gridcular prefix
// costs just one additional hash update. Like Michi's xxHash keys, these are
// 64-bit fingerprints rather than collision-free strings. No dependency needed.
const (
	spatialHashOffset uint64 = 14695981039346656037
	spatialHashPrime  uint64 = 1099511628211
)

func spatialHashByte(h uint64, b byte) uint64 {
	return (h ^ uint64(b)) * spatialHashPrime
}

// Precompute the correspondence between each original gridcular index and
// its transformed index for each of the eight board symmetries.
func spatialPermutations() [8][len(gridcular)]uint8 {
	var result [8][len(gridcular)]uint8
	positions := make(map[patternOffset]int, len(gridcular))
	for i, o := range gridcular {
		positions[o] = i
	}
	for t := range result {
		for i, o := range gridcular {
			x, y := gridTransform(o.x, o.y, t)
			j, ok := positions[patternOffset{x, y}]
			if !ok {
				panic("invalid gridcular symmetry")
			}
			result[t][i] = uint8(j)
		}
	}
	return result
}

func gridTransform(x, y, t int) (int, int) {
	switch t {
	case 0:
		return x, y
	case 1:
		return x, -y
	case 2:
		return -x, y
	case 3:
		return -x, -y
	case 4:
		return -y, x
	case 5:
		return -y, -x
	case 6:
		return y, x
	default:
		return y, -x
	}
}

func rotatedPattern(original string, t int, positions map[patternOffset]int) (string, error) {
	b := make([]byte, len(original))
	for i := range b {
		o := gridcular[i]
		x, y := gridTransform(o.x, o.y, t)
		j, ok := positions[patternOffset{x, y}]
		if !ok || j >= len(original) {
			return "", fmt.Errorf("invalid spatial permutation %d at %d", t, i)
		}
		b[i] = original[j]
	}
	return string(b), nil
}

var spatialID = regexp.MustCompile(`\(s:(\d+)\)`)

// LoadLargePatterns reads the original Michi probability and spatial files.
// The probabilities are associated by their pattern ID. Both files are required.
// A probability line of the form "0.005 no correction (s:123)" protects
// that ID from automatic abrupt-drop correction.
// "0.005 no cfg (s:123)" requests that search omit its CFG prior.
// Both directives may be combined. "no cfg" alone does not disable
// abrupt-drop correction.
func LoadLargePatterns(probPath, spatPath string) (*LargePatterns, error) {
	pf, err := os.Open(probPath)
	if err != nil {
		return nil, err
	}
	defer pf.Close()

	probs := make(map[int]float64)
	flagsByID := make(map[int]PatternFlag)

	// Duplicate probability IDs retain last-entry-wins semantics.
	scan := bufio.NewScanner(pf)

	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		f := strings.Fields(line)
		if len(f) < 4 {
			return nil, fmt.Errorf(
				"%s: malformed probability line %q", probPath, line)
		}

		prob, e := strconv.ParseFloat(f[0], 64)
		if e != nil {
			return nil, e
		}

		idtext := spatialID.FindStringSubmatch(line)
		if len(idtext) != 2 {
			return nil, fmt.Errorf(
				"%s: missing spatial ID in %q", probPath, line)
		}

		id, e := strconv.Atoi(idtext[1])
		if e != nil {
			return nil, e
		}

		if math.IsNaN(prob) || math.IsInf(prob, 0) ||
			prob < -1 || prob > 1 {
			return nil, fmt.Errorf(
				"invalid pattern score for pattern %d (expected -1..1)", id)
		}

		probs[id] = prob

		// Last entry wins for directives as well as probabilities.
		if flags := parsePatternFlags(f[1:]); flags != PatternNone {
			flagsByID[id] = flags
		} else {
			delete(flagsByID, id)
		}
	}

	if err := scan.Err(); err != nil {
		return nil, err
	}

	sf, err := os.Open(spatPath)
	if err != nil {
		return nil, err
	}
	defer sf.Close()

	result := &LargePatterns{
		Entries: make(map[uint64]float64),
		ids:     make(map[uint64]int),
		flags:   make(map[int]PatternFlag),
	}

	// Temporary tables are needed only for load-time score correction.
	base := make(map[int]float64)
	byID := make(map[int][]uint64)
	permutations := spatialPermutations()
	var candidates []patternPrefix

	scan = bufio.NewScanner(sf)

	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		f := strings.Fields(line)
		if len(f) < 3 {
			return nil, fmt.Errorf(
				"%s: malformed spatial line %q", spatPath, line)
		}

		id, e := strconv.Atoi(f[0])
		if e != nil {
			return nil, e
		}

		pattern := f[2]

		if len(pattern) > len(gridcular) {
			return nil, fmt.Errorf("pattern %d is too long", id)
		}

		validSize := false

		for _, sz := range gridcularSizes[1:] {
			if sz == len(pattern) {
				validSize = true
				break
			}
		}

		if !validSize {
			return nil, fmt.Errorf(
				"pattern %d length %d is not a gridcular size",
				id, len(pattern))
		}

		for _, c := range pattern {
			if c != 'X' && c != 'O' && c != '.' &&
				c != '#' && c != 'x' && c != ' ' {
				return nil, fmt.Errorf(
					"pattern %d invalid symbol %q", id, c)
			}
		}

		// Experimental restriction on loaded pattern sizes.
		// Zero means that all pattern sizes are permitted.
		if MaxPatternPoints > 0 && len(pattern) > MaxPatternPoints {
			continue
		}

		prob, ok := probs[id]
		if !ok {
			prob = 0
		}

		// Retain directives only for loaded patterns.
		if flags := flagsByID[id]; flags != PatternNone {
			result.flags[id] = flags
		}

		// Remember canonical prefixes for the second,
		// size-ordered score correction pass.
		prefix := spatialHashOffset
		hashes := make([]uint64, 0, len(gridcularSizes)-1)
		next := 1

		for j := 0; j < len(pattern); j++ {
			prefix = spatialHashByte(prefix, pattern[j])

			if next < len(gridcularSizes) &&
				j+1 == gridcularSizes[next] {
				hashes = append(hashes, prefix)
				next++
			}
		}

		candidates = append(candidates, patternPrefix{
			id:       id,
			size:     len(pattern),
			hash:     prefix,
			prefixes: hashes,
		})

		// Generate all eight symmetries.
		for t := 0; t < 8; t++ {
			hash := spatialHashOffset

			for i := 0; i < len(pattern); i++ {
				hash = spatialHashByte(
					hash, pattern[permutations[t][i]])
			}

			if _, exists := result.Entries[hash]; !exists {
				result.Entries[hash] = prob
				result.ids[hash] = id
				base[id] = prob
				byID[id] = append(byID[id], hash)
			}
		}

		for i, size := range gridcularSizes {
			if size == len(pattern) {
				result.lengths[i] = true
				break
			}
		}

		result.Count++
	}

	if err := scan.Err(); err != nil {
		return nil, err
	}

	// Fix abrupt probability drops after all retained IDs are loaded.
	result.correctAbruptDrops(candidates, base, byID)

	return result, nil
}

// correctAbruptDrops examines increasingly specific prefixes in size order.
// Compare only consecutive *available* matches. When a probability falls
// below one tenth of the previous one, AND the absolute drop exceeds 0.03,
// add half the previous probability.
// A correction is applied to all eight symmetries of the retained pattern ID.
// Neither source file is modified.
func (db *LargePatterns) correctAbruptDrops(patterns []patternPrefix, base map[int]float64, byID map[int][]uint64) {
	sort.Slice(patterns, func(i, j int) bool {
		if patterns[i].size != patterns[j].size {
			return patterns[i].size < patterns[j].size
		}
		return patterns[i].id < patterns[j].id
	})

	seen := make(map[int]bool)
	for _, pattern := range patterns {
		id, exists := db.ids[pattern.hash]
		if !exists || seen[id] {
			continue // a duplicate symmetry belongs to an earlier ID
		}
		seen[id] = true
		// Protected scores still serve as prefixes for more specific patterns.
		if db.flags[id]&PatternNoCorrection != 0 {
			continue
		}
		if len(pattern.prefixes) < 2 {
			continue
		}

		var previous float64
		havePrevious := false
		for _, prefix := range pattern.prefixes[:len(pattern.prefixes)-1] {
			pid, ok := db.ids[prefix]
			if !ok {
				continue
			}
			v := base[pid]
			previous, havePrevious = v, true
		}
		if !havePrevious || previous <= 0 {
			continue
		}
		current := base[id]
		if current < 0 || current >= previous/10 || previous-current <= 0.03 { // both thresholds must be exceeded
			continue
		}
		corrected := math.Min(1, current+previous/2)
		base[id] = corrected
		for _, hash := range byID[id] {
			db.Entries[hash] = corrected
		}
	}
}

// PatternMatches returns every spatial pattern matching at pt, in ascending
// neighborhood size. Unlike Extract, it intentionally ignores any early-
// termination heuristic so that diagnostics reveal *all* matching IDs.
type PatternMatch struct {
	ID          int
	Size        int
	Probability float64
}

func (db *LargePatterns) PatternMatches(p *Position, pt int) []PatternMatch {
	if db == nil || len(db.Entries) == 0 || !p.Valid(pt) {
		return nil
	}
	row, col := pt/W-(N-p.Size), pt%W
	hash := spatialHashOffset
	nextSize := 1
	var matches []PatternMatch
	for i, o := range gridcular {
		r, c := row-o.y, col+o.x
		var symbol byte
		if r < 1 || r > p.Size || c < 1 || c > p.Size {
			symbol = '#'
		} else {
			switch p.Color[(r+N-p.Size)*W+c] {
			case Empty:
				symbol = '.'
			case Out:
				symbol = '#'
			case p.ToPlay:
				symbol = 'X'
			default:
				symbol = 'O'
			}
		}
		hash = spatialHashByte(hash, symbol)
		if nextSize < len(gridcularSizes) && i+1 == gridcularSizes[nextSize] {
			if db.lengths[nextSize] {
				if value, ok := db.Entries[hash]; ok {
					matches = append(matches, PatternMatch{
						ID: db.ids[hash], Size: i + 1, Probability: value,
					})
				}
			}
			nextSize++
		}
	}
	return matches
}

// DiagnosePattern is a read-only GTP diagnostic of the current board position.
func DiagnosePattern(db *LargePatterns, p *Position, pt int) string {
	if db == nil || len(db.Entries) == 0 {
		return "Large spatial patterns are not loaded.\n"
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Pattern matches for %s (%s to play):\n", CoordToString(pt),
		map[uint8]string{Black: "Black", White: "White"}[p.ToPlay])
	matches := db.PatternMatches(p, pt)
	if len(matches) == 0 {
		out.WriteString("No matching spatial patterns.\n")
		return out.String()
	}
	out.WriteString("Size    ID       Signed score\n")
	for _, match := range matches {
		fmt.Fprintf(&out, "%-7d %-8d %.6f", match.Size, match.ID, match.Probability)
		flags := db.flags[match.ID]
		if flags&PatternNoCFG != 0 {
			out.WriteString(" no-cfg")
		}
		if flags&PatternNoCorrection != 0 {
			out.WriteString(" no-correction")
		}
		out.WriteByte('\n')
	}
	return out.String()
}

// Precompute the board index of each gridcular point for every board size.
// Index zero is always outside the playable board (Color[0] == Out).
// This avoids coordinate arithmetic and boundary checks in Extract.
var patternPoints [N + 1][BoardSize][len(gridcular)]uint16

func init() {
	for size := 2; size <= N; size++ {
		top := N - size + 1
		for row := top; row <= N; row++ {
			for col := 1; col <= size; col++ {
				pt := row*W + col
				for i, o := range gridcular {
					r, c := row-o.y, col+o.x
					if r >= top && r <= N && c >= 1 && c <= size {
						patternPoints[size][pt][i] = uint16(r*W + c)
					}
					// Off-board entries remain zero.
				}
			}
		}
	}
}

// Extract returns the longest matching pattern's signed score
// and its directives. A longer untagged match replaces any shorter tagged
// match. A zero score is still a match; no match returns (0, PatternNone).
// Color codes in the spatial file are relative to the side to move.
func (db *LargePatterns) Extract(p *Position, pt int) (float64, PatternFlag) {
	if db == nil || len(db.Entries) == 0 || !p.Valid(pt) {
		return 0, PatternNone
	}

	points := &patternPoints[p.Size][pt]
	hash := spatialHashOffset
	prob := 0.0
	var matchedHash uint64
	matched := false
	nextSize := 1
	misses := 0

	for i, index := range points {
		// Experimental restriction on spatial pattern size.
		if MaxPatternPoints > 0 && i >= MaxPatternPoints {
			break
		}

		var symbol byte
		switch p.Color[index] {
		case Empty:
			symbol = '.'
		case Out:
			symbol = '#'
		case p.ToPlay:
			symbol = 'X'
		default:
			symbol = 'O'
		}

		hash = spatialHashByte(hash, symbol)

		if nextSize < len(gridcularSizes) && i+1 == gridcularSizes[nextSize] {
			if db.lengths[nextSize] {
				if value, ok := db.Entries[hash]; ok {
					prob = value
					matchedHash = hash
					matched = true
					misses = 0
				} else {
					// Stop after two consecutive unsuccessful lookups.
					misses++
					if misses >= 2 {
						break
					}
				}
			}
			nextSize++
		}
	}

	var flags PatternFlag
	if matched && len(db.flags) != 0 {
		flags = db.flags[db.ids[matchedHash]]
	}

	return prob, flags
}

// localPattern identifies the same distance band as the CFG prior.
func LocalPattern(distance int) bool {
	return distance >= 1 && distance <= len(PriorCFG)
}

// signedPatternBonus returns a signed weight, not a signed visit count.
func signedPatternBonus(score float64) float64 {
	return math.Copysign(math.Sqrt(math.Abs(score))*PriorLargePattern, score)
}

func PatternBonus(prob, bestLocal float64, local bool) float64 {
	// Explicit penalties are never suppressed by the urgent-pattern heuristic.
	if prob <= 0 {
		return signedPatternBonus(prob)
	}

	// If we have found an urgent pattern, surpress scores of non-local patterns
	// unless they are high enough
	if !local && bestLocal >= UrgentPatternScore && prob < TenukiPatternScore {
		return 0
	}

	return signedPatternBonus(prob)
}

// ActivateLargePatterns is intended for the engine initialization or tests.
func ActivateLargePatterns(probPath, spatPath string) error {
	db, err := LoadLargePatterns(probPath, spatPath)
	if err != nil {
		return err
	}
	HobotPatterns = db
	return nil
}

// DrawPattern renders the exact gridcular prefix used by large-pattern matching.
// Size is the number of sampled intersections, not the width of the drawing.
// X/O are relative to the side to move; spaces are unsampled intersections.
// The drawing is followed by a one-line representation in gridcular order.
func DrawPattern(p *Position, size, pt int) (string, error) {
	validSize := false
	for _, n := range gridcularSizes[1:] {
		if size == n {
			validSize = true
			break
		}
	}
	if !validSize {
		return "", fmt.Errorf("unsupported pattern size %d; use one of %v", size, gridcularSizes[1:])
	}
	if !p.Valid(pt) {
		return "", fmt.Errorf("invalid pattern point")
	}

	var radius int
	for _, o := range gridcular[:size] {
		if x := AbsInt(o.x); x > radius {
			radius = x
		}
		if y := AbsInt(o.y); y > radius {
			radius = y
		}
	}

	width := 2*radius + 1
	canvas := make([][]byte, width)
	for i := range canvas {
		canvas[i] = []byte(strings.Repeat(" ", width))
	}

	var linear strings.Builder
	linear.Grow(size)

	row, col := pt/W-(N-p.Size), pt%W
	for _, o := range gridcular[:size] {
		r, c := row-o.y, col+o.x
		symbol := byte('#')
		if r >= 1 && r <= p.Size && c >= 1 && c <= p.Size {
			switch p.Color[(r+N-p.Size)*W+c] {
			case Empty:
				symbol = '.'
			case Out:
				symbol = '#'
			case p.ToPlay:
				symbol = 'X'
			default:
				symbol = 'O'
			}
		}

		canvas[radius-o.y][radius+o.x] = symbol
		linear.WriteByte(symbol)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "Pattern %d at %s (X = to play, O = opponent, # = off-board):\n", size, CoordToString(pt))

	for _, line := range canvas {
		for j, symbol := range line {
			if j > 0 {
				out.WriteByte(' ')
			}
			out.WriteByte(symbol)
		}
		out.WriteByte('\n')
	}

	out.WriteByte('\n')
	out.WriteString(linear.String())
	out.WriteByte('\n')

	return out.String(), nil
}
