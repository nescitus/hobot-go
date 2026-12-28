package board

// Literal port of Hobot-C's 13 pat3 templates and their color, rotation,
// reflection and wildcard expansion. Uses incremental Env4/Env4D codes.
var pat3src = [...]string{
	"XOX...???", "XO....?.?", "XO?X..x.?", ".O.X.....",
	"XO?O.o?o?", "XO?O.X???", "?X?O.Oooo", "OX?o.O???",
	"X.?O.?##?", "OX?X.O###", "?X?x.O###", "?XOx.x###", "?OXX.O###",
}
var pat3set [8192]byte

func init() {
	for _, s := range pat3src {
		a := [9]byte{}
		copy(a[:], s)
		patTransform(a)
	}
}
func patTransform(a [9]byte) {
	// All eight dihedral symmetries, and both color perspectives.
	for mirror := 0; mirror < 2; mirror++ {
		for rotation := 0; rotation < 4; rotation++ {
			b := a
			if mirror == 1 {
				for i := 0; i < 3; i++ {
					b[i*3], b[i*3+2] = b[i*3+2], b[i*3]
				}
			}
			for r := 0; r < rotation; r++ {
				b = [9]byte{b[6], b[3], b[0], b[7], b[4], b[1], b[8], b[5], b[2]}
			}
			patExpand(b, 0)
			for i, c := range b {
				switch c {
				case 'X':
					b[i] = 'O'
				case 'O':
					b[i] = 'X'
				case 'x':
					b[i] = 'o'
				case 'o':
					b[i] = 'x'
				}
			}
			patExpand(b, 0)
		}
	}
}
func patExpand(a [9]byte, i int) {
	if i == 9 {
		// Cardinal order N E S W, diagonal order NE SE SW NW.
		order := [8]int{1, 5, 7, 3, 2, 8, 6, 0}
		var code uint16
		for k, idx := range order {
			var color uint16
			switch a[idx] {
			case '#':
				color = 1
			case 'O':
				color = 2
			case 'X':
				color = 3
			}
			shift := uint(k)
			if k >= 4 {
				shift = uint(k-4) + 8
			}
			code |= (color & 1) << shift
			code |= ((color >> 1) & 1) << (shift + 4)
		}
		pat3set[code>>3] |= 1 << uint(code&7)
		return
	}
	var options string
	switch a[i] {
	case '?':
		options = "XO.#"
	case 'x':
		options = "O.#"
	case 'o':
		options = "X.#"
	default:
		patExpand(a, i+1)
		return
	}
	for j := 0; j < len(options); j++ {
		a[i] = options[j]
		patExpand(a, i+1)
	}
}
func (p *Position) Pat3(pt int) bool {
	code := uint16(p.Env4D[pt])<<8 | uint16(p.Env4[pt])
	return pat3set[code>>3]&(1<<uint(code&7)) != 0
}
