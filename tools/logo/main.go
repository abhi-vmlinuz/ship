// Command logo renders the ship logo as terminal art.
//
//	go run ./tools/logo -out internal/brand/logo.ansi
//	go run ./tools/logo -ascii -out internal/brand/logo.txt
package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

type pt struct{ x, y float64 }

type rgb struct{ r, g, b float64 }

type shape struct {
	pts   []pt
	color rgb
	alpha float64
	grad  func(pt) rgb
}

type stroke struct {
	pts   []pt
	width float64
	color rgb
	alpha float64
}

func quad(p0, p1, p2 pt, n int) []pt {
	var out []pt
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		x := (1-t)*(1-t)*p0.x + 2*(1-t)*t*p1.x + t*t*p2.x
		y := (1-t)*(1-t)*p0.y + 2*(1-t)*t*p1.y + t*t*p2.y
		out = append(out, pt{x, y})
	}
	return out
}

func hexRGB(h string) rgb {
	var r, g, b int
	fmt.Sscanf(h, "#%02x%02x%02x", &r, &g, &b)
	return rgb{float64(r), float64(g), float64(b)}
}

func lerp(a, b rgb, t float64) rgb {
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

func inside(p pt, pts []pt) bool {
	in := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		pi, pj := pts[i], pts[j]
		if (pi.y > p.y) != (pj.y > p.y) && p.x < (pj.x-pi.x)*(p.y-pi.y)/(pj.y-pi.y)+pi.x {
			in = !in
		}
	}
	return in
}

func segDist(p, a, b pt) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	if dx == 0 && dy == 0 {
		return math.Hypot(p.x-a.x, p.y-a.y)
	}
	t := ((p.x-a.x)*dx + (p.y-a.y)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(p.x-(a.x+t*dx), p.y-(a.y+t*dy))
}

func main() {
	const w, h = 52, 52 // sample grid: 52 columns, 26 half-block rows
	const ss = 2        // supersampling per axis
	ascii := flag.Bool("ascii", false, "shade preview instead of colored half blocks")
	out := flag.String("out", "", "write to this file instead of stdout")
	flag.Parse()
	dst := io.Writer(os.Stdout)
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer f.Close()
		dst = f
	}

	bg := hexRGB("#1c1c1c")
	badgeTop, badgeBot := hexRGB("#2563EB"), hexRGB("#0F2E7A")
	cube := hexRGB("#67E8F9")
	white := rgb{255, 255, 255}

	hexagon := []pt{{234, 41}, {278, 41}, {431, 129}, {453, 168}, {453, 344}, {431, 383}, {278, 471}, {234, 471}, {81, 383}, {59, 344}, {59, 168}, {81, 129}}
	hull := []pt{{114, 268}, {332, 268}, {346, 256}, {396, 256}, {400, 264}, {360, 330}, {344, 338}, {150, 338}, {136, 329}, {110, 278}}
	bridge := []pt{{136, 254}, {136, 190}, {144, 182}, {170, 182}, {178, 188}, {186, 218}, {186, 254}}

	// The ship group carries translate(0,-14), baked in here.
	wave := []pt{{108, 348}}
	wave = append(wave, quad(pt{108, 348}, pt{152, 328}, pt{196, 348}, 12)...)
	wave = append(wave, quad(pt{196, 348}, pt{240, 368}, pt{284, 348}, 12)...)
	wave = append(wave, quad(pt{284, 348}, pt{328, 368}, pt{372, 348}, 12)...)
	wave = append(wave, quad(pt{372, 348}, pt{390, 339}, pt{404, 345}, 8)...)
	wake := []pt{{148, 382}}
	wake = append(wake, quad(pt{148, 382}, pt{188, 366}, pt{228, 382}, 12)...)
	wake = append(wake, quad(pt{228, 382}, pt{268, 398}, pt{308, 382}, 12)...)
	wake = append(wake, quad(pt{308, 382}, pt{336, 372}, pt{362, 382}, 8)...)

	rect := func(x, y, rw, rh float64, c rgb, a float64) shape {
		return shape{pts: []pt{{x, y}, {x + rw, y}, {x + rw, y + rh}, {x, y + rh}}, color: c, alpha: a}
	}
	shapes := []shape{
		{pts: hexagon, alpha: 1, grad: func(p pt) rgb { return lerp(badgeTop, badgeBot, (p.y-28)/456) }},
		{pts: hull, color: white, alpha: 1},
		{pts: bridge, color: white, alpha: 1},
		rect(192, 196, 54, 44, white, 1),
		rect(256, 196, 54, 44, white, 1),
		rect(256, 142, 54, 44, cube, 1),
	}
	strokes := []stroke{
		{pts: wave, width: 18, color: cube, alpha: 1},
		{pts: wake, width: 12, color: white, alpha: 0.45},
	}

	grid := make([][]rgb, h)
	for y := range grid {
		grid[y] = make([]rgb, w)
		for x := range grid[y] {
			acc := rgb{0, 0, 0}
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					p := pt{(float64(x) + (float64(sx)+0.5)/ss) * 512 / w, (float64(y) + (float64(sy)+0.5)/ss) * 512 / h}
					c := bg
					for _, s := range shapes {
						if inside(p, s.pts) {
							sc := s.color
							if s.grad != nil {
								sc = s.grad(p)
							}
							c = lerp(c, sc, s.alpha)
						}
					}
					for _, s := range strokes {
						d := math.Inf(1)
						for i := 1; i < len(s.pts); i++ {
							d = math.Min(d, segDist(p, s.pts[i-1], s.pts[i]))
						}
						if d <= s.width/2 {
							c = lerp(c, s.color, s.alpha)
						}
					}
					acc = rgb{acc.r + c.r, acc.g + c.g, acc.b + c.b}
				}
			}
			n := float64(ss * ss)
			grid[y][x] = rgb{acc.r / n, acc.g / n, acc.b / n}
		}
	}

	to256 := func(c rgb) int {
		r, g, b := int(c.r), int(c.g), int(c.b)
		if abs(r-g) < 8 && abs(g-b) < 8 {
			gray := 232 + (r-8)*24/247
			if gray < 232 {
				gray = 16
			}
			if gray > 255 {
				gray = 255
			}
			return gray
		}
		q := func(v int) int { return int(math.Round(float64(v) / 51)) }
		return 16 + 36*q(r) + 6*q(g) + q(b)
	}

	if *ascii {
		ramp := []rune(" .:-=+*#%@")
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c := grid[y][x]
				lum := (0.2126*c.r + 0.7152*c.g + 0.0722*c.b) / 255
				fmt.Fprintf(dst, "%c", ramp[int(lum*float64(len(ramp)-1))])
			}
			fmt.Fprintln(dst)
		}
		return
	}

	var b strings.Builder
	for y := 0; y < h; y += 2 {
		for x := 0; x < w; x++ {
			fmt.Fprintf(&b, "\x1b[38;5;%d;48;5;%dm▀", to256(grid[y][x]), to256(grid[y+1][x]))
		}
		b.WriteString("\x1b[0m\n")
	}
	fmt.Fprint(dst, b.String())
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
