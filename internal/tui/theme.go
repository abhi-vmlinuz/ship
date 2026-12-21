package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/abhi-vmlinuz/ship/internal/config"
)

// RGB is a 24-bit color.
type RGB struct {
	R, G, B uint8
}

func (c RGB) fg() string { return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.R, c.G, c.B) }
func (c RGB) bg() string { return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", c.R, c.G, c.B) }

// ThemeDefinition defines a named color palette matching ~/projects/ports.
// Bg == nil means transparent terminal background (Default / Terminal).
type ThemeDefinition struct {
	ID        string
	Name      string
	Bg        *RGB
	Accent    RGB
	Secondary RGB
	Text      RGB
	Muted     RGB
	Green     RGB
	Red       RGB
	Yellow    RGB
	Magenta   RGB
}

// AvailableThemes holds all 16 palettes ported from ~/projects/ports.
// The default theme (index 0) leaves the terminal background transparent.
var AvailableThemes = []ThemeDefinition{
	{
		ID:        "default",
		Name:      "Default (Terminal)",
		Bg:        nil,
		Accent:    RGB{0, 215, 255},
		Secondary: RGB{0, 175, 255},
		Text:      RGB{255, 255, 255},
		Muted:     RGB{128, 128, 128},
		Green:     RGB{0, 255, 128},
		Red:       RGB{255, 85, 85},
		Yellow:    RGB{255, 215, 0},
		Magenta:   RGB{215, 135, 255},
	},
	{
		ID:        "catppuccin",
		Name:      "Catppuccin Mocha",
		Bg:        &RGB{30, 30, 46},
		Accent:    RGB{203, 166, 247},
		Secondary: RGB{137, 220, 235},
		Text:      RGB{205, 214, 244},
		Muted:     RGB{88, 91, 112},
		Green:     RGB{166, 227, 161},
		Red:       RGB{243, 139, 168},
		Yellow:    RGB{249, 226, 175},
		Magenta:   RGB{245, 194, 231},
	},
	{
		ID:        "nord",
		Name:      "Nord",
		Bg:        &RGB{46, 52, 64},
		Accent:    RGB{136, 192, 208},
		Secondary: RGB{129, 161, 193},
		Text:      RGB{236, 239, 244},
		Muted:     RGB{67, 76, 94},
		Green:     RGB{163, 190, 140},
		Red:       RGB{191, 97, 106},
		Yellow:    RGB{235, 203, 139},
		Magenta:   RGB{180, 142, 173},
	},
	{
		ID:        "dracula",
		Name:      "Dracula",
		Bg:        &RGB{40, 42, 54},
		Accent:    RGB{189, 147, 249},
		Secondary: RGB{139, 233, 253},
		Text:      RGB{248, 248, 242},
		Muted:     RGB{98, 114, 164},
		Green:     RGB{80, 250, 123},
		Red:       RGB{255, 85, 85},
		Yellow:    RGB{241, 250, 140},
		Magenta:   RGB{255, 121, 198},
	},
	{
		ID:        "gruvbox",
		Name:      "Gruvbox Dark",
		Bg:        &RGB{40, 40, 40},
		Accent:    RGB{254, 128, 25},
		Secondary: RGB{131, 165, 152},
		Text:      RGB{235, 219, 178},
		Muted:     RGB{102, 92, 84},
		Green:     RGB{184, 187, 38},
		Red:       RGB{251, 73, 52},
		Yellow:    RGB{250, 189, 47},
		Magenta:   RGB{211, 134, 155},
	},
	{
		ID:        "tokyo_night",
		Name:      "Tokyo Night",
		Bg:        &RGB{26, 27, 38},
		Accent:    RGB{187, 154, 247},
		Secondary: RGB{125, 207, 255},
		Text:      RGB{192, 202, 245},
		Muted:     RGB{65, 72, 104},
		Green:     RGB{158, 206, 106},
		Red:       RGB{247, 118, 142},
		Yellow:    RGB{224, 175, 104},
		Magenta:   RGB{187, 154, 247},
	},
	{
		ID:        "rose_pine",
		Name:      "Rose Pine",
		Bg:        &RGB{25, 23, 36},
		Accent:    RGB{235, 111, 146},
		Secondary: RGB{156, 207, 216},
		Text:      RGB{224, 222, 244},
		Muted:     RGB{110, 106, 134},
		Green:     RGB{49, 116, 143},
		Red:       RGB{235, 111, 146},
		Yellow:    RGB{246, 193, 119},
		Magenta:   RGB{196, 167, 231},
	},
	{
		ID:        "one_dark",
		Name:      "One Dark",
		Bg:        &RGB{40, 44, 52},
		Accent:    RGB{97, 175, 239},
		Secondary: RGB{198, 120, 221},
		Text:      RGB{171, 178, 191},
		Muted:     RGB{75, 82, 99},
		Green:     RGB{152, 195, 121},
		Red:       RGB{224, 108, 117},
		Yellow:    RGB{229, 192, 123},
		Magenta:   RGB{198, 120, 221},
	},
	{
		ID:        "monokai",
		Name:      "Monokai Pro",
		Bg:        &RGB{45, 42, 46},
		Accent:    RGB{255, 97, 136},
		Secondary: RGB{120, 220, 232},
		Text:      RGB{252, 252, 250},
		Muted:     RGB{114, 112, 114},
		Green:     RGB{169, 220, 106},
		Red:       RGB{255, 97, 136},
		Yellow:    RGB{255, 216, 102},
		Magenta:   RGB{171, 157, 242},
	},
	{
		ID:        "kanagawa",
		Name:      "Kanagawa",
		Bg:        &RGB{31, 31, 40},
		Accent:    RGB{155, 206, 180},
		Secondary: RGB{126, 156, 216},
		Text:      RGB{220, 223, 228},
		Muted:     RGB{84, 84, 109},
		Green:     RGB{152, 187, 108},
		Red:       RGB{232, 134, 138},
		Yellow:    RGB{230, 195, 132},
		Magenta:   RGB{149, 127, 184},
	},
	{
		ID:        "cyberpunk",
		Name:      "Cyberpunk Neon",
		Bg:        &RGB{20, 16, 38},
		Accent:    RGB{255, 0, 127},
		Secondary: RGB{0, 240, 255},
		Text:      RGB{240, 240, 255},
		Muted:     RGB{70, 50, 95},
		Green:     RGB{57, 255, 20},
		Red:       RGB{255, 49, 49},
		Yellow:    RGB{255, 238, 0},
		Magenta:   RGB{255, 0, 127},
	},
	{
		ID:        "everforest",
		Name:      "Everforest",
		Bg:        &RGB{43, 51, 57},
		Accent:    RGB{167, 192, 128},
		Secondary: RGB{127, 187, 179},
		Text:      RGB{211, 198, 170},
		Muted:     RGB{79, 88, 94},
		Green:     RGB{167, 192, 128},
		Red:       RGB{230, 126, 128},
		Yellow:    RGB{219, 188, 127},
		Magenta:   RGB{211, 134, 155},
	},
	{
		ID:        "ayu",
		Name:      "Ayu Dark",
		Bg:        &RGB{15, 20, 25},
		Accent:    RGB{255, 180, 84},
		Secondary: RGB{57, 186, 230},
		Text:      RGB{203, 204, 198},
		Muted:     RGB{36, 42, 54},
		Green:     RGB{170, 217, 76},
		Red:       RGB{240, 113, 120},
		Yellow:    RGB{255, 180, 84},
		Magenta:   RGB{210, 166, 255},
	},
	{
		ID:        "synthwave",
		Name:      "Synthwave '84",
		Bg:        &RGB{38, 25, 60},
		Accent:    RGB{254, 68, 153},
		Secondary: RGB{249, 126, 240},
		Text:      RGB{240, 238, 255},
		Muted:     RGB{63, 40, 97},
		Green:     RGB{114, 241, 184},
		Red:       RGB{254, 68, 68},
		Yellow:    RGB{254, 235, 100},
		Magenta:   RGB{249, 126, 240},
	},
	{
		ID:        "solarized",
		Name:      "Solarized Dark",
		Bg:        &RGB{0, 43, 54},
		Accent:    RGB{42, 161, 152},
		Secondary: RGB{38, 139, 210},
		Text:      RGB{238, 232, 213},
		Muted:     RGB{88, 110, 117},
		Green:     RGB{133, 153, 0},
		Red:       RGB{220, 50, 47},
		Yellow:    RGB{181, 137, 0},
		Magenta:   RGB{211, 54, 130},
	},
	{
		ID:        "matrix",
		Name:      "Matrix",
		Bg:        &RGB{10, 15, 10},
		Accent:    RGB{0, 255, 65},
		Secondary: RGB{0, 204, 51},
		Text:      RGB{180, 255, 180},
		Muted:     RGB{20, 35, 20},
		Green:     RGB{0, 255, 65},
		Red:       RGB{255, 65, 65},
		Yellow:    RGB{200, 255, 0},
		Magenta:   RGB{0, 255, 65},
	},
}

func themeIndex(id string) int {
	clean := strings.ToLower(strings.TrimSpace(id))
	clean = strings.ReplaceAll(clean, "-", "_")
	clean = strings.ReplaceAll(clean, " ", "_")
	for i, t := range AvailableThemes {
		if t.ID == clean || strings.ToLower(t.Name) == strings.ToLower(id) {
			return i
		}
	}
	return 0 // Default (Terminal)
}

func (m Model) theme() ThemeDefinition {
	if m.ThemeIdx < 0 || m.ThemeIdx >= len(AvailableThemes) {
		return AvailableThemes[0]
	}
	return AvailableThemes[m.ThemeIdx]
}

// baseSGR returns the active theme's base foreground/background escape.
// Default (Terminal) returns "" so it inherits the user's terminal background.
func (m Model) baseSGR() string {
	if m.NoColor {
		return ""
	}
	t := m.theme()
	if t.Bg == nil {
		return ""
	}
	return t.Text.fg() + t.Bg.bg()
}

func (m Model) styleSeq(st style) string {
	t := m.theme()
	if t.ID == "default" {
		return string(st)
	}
	switch st {
	case styleBold:
		return "\x1b[1m"
	case styleDim:
		return "\x1b[2m"
	case styleHeader:
		if t.Bg != nil {
			return "\x1b[1m" + t.Text.fg() + t.Bg.bg()
		}
		return "\x1b[1m" + t.Text.fg()
	case styleSelect:
		if t.Bg != nil {
			return "\x1b[1m" + t.Bg.fg() + t.Accent.bg()
		}
		return "\x1b[1;38;5;255;48;5;24m"
	case styleBorder:
		return t.Muted.fg()
	case styleActive:
		return t.Accent.fg()
	case styleTitle:
		return "\x1b[1m" + t.Text.fg()
	case styleWhite:
		return t.Text.fg()
	case styleMuted:
		return t.Muted.fg()
	case styleGreen:
		return t.Green.fg()
	case styleYellow:
		return t.Yellow.fg()
	case styleRed:
		return t.Red.fg()
	case styleMagenta:
		return t.Magenta.fg()
	default:
		return string(st)
	}
}

func themeFilePath() string {
	return filepath.Join(config.ConfigDir(), "theme")
}

func loadSavedTheme() int {
	b, err := os.ReadFile(themeFilePath())
	if err != nil {
		return 0
	}
	return themeIndex(string(b))
}

func saveTheme(id string) {
	p := themeFilePath()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	_ = os.WriteFile(p, []byte(id+"\n"), 0o644)
}
