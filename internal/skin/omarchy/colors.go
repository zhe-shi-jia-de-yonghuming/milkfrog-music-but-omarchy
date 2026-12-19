// Package omarchy is a live skin that follows the active Omarchy desktop theme
// colors (~/.local/state/omarchy/current/theme/colors.toml) and window
// transparency mode (opaque / transparent / glassy).
package omarchy

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// TransparencyMode mirrors omarchy-hyprland-window-transparency's three states.
type TransparencyMode uint8

const (
	ModeTransparent TransparencyMode = iota
	ModeOpaque
	ModeGlassy
)

// Palette holds the parsed colors from Omarchy's colors.toml.
type Palette struct {
	Mode              string
	Dark              bool
	Accent            ui.Color
	Selection         ui.Color
	Muted             ui.Color
	Background        ui.Color
	DarkBackground    ui.Color
	DarkerBackground  ui.Color
	LighterBackground ui.Color
	Foreground        ui.Color
	DarkForeground    ui.Color
	LightForeground   ui.Color
	BrightForeground  ui.Color
	Red               ui.Color
	Yellow            ui.Color
	Orange            ui.Color
	Green             ui.Color
	Cyan              ui.Color
	Blue              ui.Color
	Magenta           ui.Color
}

// parseColorsTOML reads key = value pairs from Omarchy's colors.toml.
// Values may be double-quoted, single-quoted, or bare, with optional trailing comments.
func parseColorsTOML(data []byte, lightModeMarker bool) (Palette, bool) {
	var p Palette
	var hasBG, hasFG bool
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(k))
		val := cleanTOMLValue(v)
		if val == "" {
			continue
		}
		if key == "mode" {
			p.Mode = strings.ToLower(val)
			continue
		}
		col, ok := parseHexColor(val)
		if !ok {
			continue
		}
		switch key {
		case "accent":
			p.Accent = col
		case "selection", "selection_background":
			p.Selection = col
		case "muted", "color8":
			if p.Muted == ui.Transparent || key == "muted" {
				p.Muted = col
			}
		case "background":
			p.Background = col
			hasBG = true
		case "dark_background":
			p.DarkBackground = col
		case "darker_background":
			p.DarkerBackground = col
		case "lighter_background":
			p.LighterBackground = col
		case "foreground":
			p.Foreground = col
			hasFG = true
		case "dark_foreground":
			p.DarkForeground = col
		case "light_foreground":
			p.LightForeground = col
		case "bright_foreground":
			p.BrightForeground = col
		case "red", "color1":
			if p.Red == ui.Transparent || key == "red" {
				p.Red = col
			}
		case "yellow", "color3":
			if p.Yellow == ui.Transparent || key == "yellow" {
				p.Yellow = col
			}
		case "orange":
			p.Orange = col
		case "green", "color2":
			if p.Green == ui.Transparent || key == "green" {
				p.Green = col
			}
		case "cyan", "color6":
			if p.Cyan == ui.Transparent || key == "cyan" {
				p.Cyan = col
			}
		case "blue", "color4":
			if p.Blue == ui.Transparent || key == "blue" {
				p.Blue = col
			}
		case "magenta", "color5":
			if p.Magenta == ui.Transparent || key == "magenta" {
				p.Magenta = col
			}
		}
	}
	if !hasBG || !hasFG {
		return Palette{}, false
	}
	switch {
	case p.Mode == "light":
		p.Dark = false
	case p.Mode == "dark":
		p.Dark = true
	case lightModeMarker:
		p.Dark = false
	default:
		p.Dark = relativeLuminance(p.Background) < 0.25
	}
	return p, true
}

// cleanTOMLValue strips quotes and trailing comments from a single-line TOML value.
func cleanTOMLValue(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if v[0] == '"' || v[0] == '\'' {
		quote := v[0]
		if end := strings.IndexByte(v[1:], quote); end >= 0 {
			return strings.TrimSpace(v[1 : 1+end])
		}
		return strings.TrimSpace(v[1:])
	}
	// Bare value: keep a leading '#' for hex colors, strip a trailing " # comment".
	if idx := strings.Index(v[1:], "#"); idx >= 0 {
		v = v[:1+idx]
	}
	return strings.TrimSpace(v)
}

func parseHexColor(s string) (ui.Color, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(s) {
	case 3:
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	case 6:
	case 8:
		s = s[:6]
	default:
		return ui.Transparent, false
	}
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return ui.Transparent, false
	}
	return ui.RGB(uint8(n>>16), uint8(n>>8), uint8(n)), true
}

// parseShellAlpha reads [bar] background-alpha from Omarchy's shell.toml.
// Returns 0 when omitted or effectively opaque (>= 0.995).
func parseShellAlpha(data []byte) float32 {
	section := ""
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if end := strings.IndexByte(line, ']'); end > 1 {
				section = strings.ToLower(strings.TrimSpace(line[1:end]))
			}
			continue
		}
		if section != "bar" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.ToLower(strings.TrimSpace(k)) != "background-alpha" {
			continue
		}
		f, err := strconv.ParseFloat(cleanTOMLValue(v), 64)
		if err != nil || f >= 0.995 || f <= 0 {
			return 0
		}
		if f < 0.55 {
			f = 0.55
		}
		return float32(f)
	}
	return 0
}

// readTransparencyMode reads Omarchy's window transparency toggle files from togglesDir.
func readTransparencyMode(togglesDir string) TransparencyMode {
	if togglesDir == "" {
		return ModeTransparent
	}
	if _, err := os.Stat(filepath.Join(togglesDir, "window-opaque.lua")); err == nil {
		return ModeOpaque
	}
	if _, err := os.Stat(filepath.Join(togglesDir, "window-glassy.lua")); err == nil {
		return ModeGlassy
	}
	return ModeTransparent
}

// surfaceAlphas computes per-surface alpha for BG, Sidebar, and Sheet.
// Text, icons, covers and accents remain 100% opaque.
func surfaceAlphas(mode TransparencyMode, shellAlpha, hyprActiveOpacity float32) (bgA, sideA, sheetA float32) {
	switch mode {
	case ModeOpaque:
		return 1, 1, 1
	case ModeGlassy:
		// Hyprland's window-glassy.lua already applies 0.75 window opacity and blur;
		// keep surface alphas light so the sidebar/main layers stay crisp without double-fading.
		return 0.90, 0.80, 0.95
	default:
		if hyprActiveOpacity > 0 && hyprActiveOpacity < 0.99 {
			return 0.96, 0.90, 0.98
		}
		if shellAlpha > 0 && shellAlpha < 0.995 {
			side := shellAlpha - 0.08
			if side < 0.55 {
				side = 0.55
			}
			sheet := shellAlpha + 0.08
			if sheet > 0.96 {
				sheet = 0.96
			}
			return shellAlpha, side, sheet
		}
		return 0.88, 0.78, 0.94
	}
}

// BuildTokens maps an Omarchy palette and transparency state into complete,
// WCAG-contrast-checked skin.Tokens.
func BuildTokens(p Palette, mode TransparencyMode, shellAlpha, hyprActiveOpacity float32) skin.Tokens {
	bg := p.Background
	text := p.Foreground

	sidebar := p.DarkBackground
	if sidebar == ui.Transparent {
		if p.Dark {
			sidebar = bg.Mix(ui.RGB(0, 0, 0), 0.22)
		} else {
			sidebar = bg.Mix(ui.RGB(0, 0, 0), 0.05)
		}
	}
	sheet := p.LighterBackground
	if sheet == ui.Transparent || sheet == bg {
		sheet = sidebar
	}

	accent := p.Accent
	if accent == ui.Transparent {
		accent = p.Blue
	}
	if accent == ui.Transparent {
		if p.Dark {
			accent = ui.Hex("#7fbbb3")
		} else {
			accent = ui.Hex("#1e66f5")
		}
	}

	// Ensure body text stays >= 4.5:1 against both BG and Sheet.
	text = ensureContrast(text, bg, sheet, extremeFor(p.Dark), 4.5)

	// Pick the most readable secondary foreground candidate from colors.toml,
	// then guarantee >= 3.4:1 contrast against both BG and Sheet.
	muted := pickMuted(p, bg, sheet, text)

	onAccent := pickOnAccent(accent, bg, p.DarkerBackground)

	selected := ensureContrast(accent, bg, sheet, text, 3.5)
	focus := ensureContrast(accent, bg, sheet, text, 3.2)

	danger := p.Red
	if danger == ui.Transparent {
		if p.Dark {
			danger = ui.Hex("#ef4444")
		} else {
			danger = ui.Hex("#dc2626")
		}
	}
	warning := p.Yellow
	if warning == ui.Transparent {
		warning = p.Orange
	}
	if warning == ui.Transparent {
		if p.Dark {
			warning = ui.Hex("#f59e0b")
		} else {
			warning = ui.Hex("#d97706")
		}
	}
	success := p.Green
	if success == ui.Transparent {
		if p.Dark {
			success = ui.Hex("#22c55e")
		} else {
			success = ui.Hex("#16a34a")
		}
	}

	hover := text.Alpha(0.06)
	press := text.Alpha(0.12)
	if p.Selection != ui.Transparent {
		hover = p.Selection.Alpha(0.42)
		press = p.Selection.Alpha(0.75)
	}

	cardShade := ui.RGBA(0, 0, 0, 0.16)
	scrim := ui.RGBA(0, 0, 0, 0.36)
	hoverA, pressA := float32(0.05), float32(0.10)
	if p.Dark {
		cardShade = ui.RGBA(0, 0, 0, 0.45)
		scrim = ui.RGBA(0, 0, 0, 0.55)
		hoverA, pressA = 0.08, 0.14
	}

	bgA, sideA, sheetA := surfaceAlphas(mode, shellAlpha, hyprActiveOpacity)

	tok := skin.Tokens{
		Dark:            p.Dark,
		BG:              bg.Alpha(bgA),
		Sidebar:         sidebar.Alpha(sideA),
		Sheet:           sheet.Alpha(sheetA),
		Text:            text,
		Muted:           muted,
		Focus:           focus,
		Faint:           muted.Alpha(0.72),
		Hairline:        muted.Alpha(0.20),
		Hover:           hover,
		Press:           press,
		Accent:          accent,
		OnAccent:        onAccent,
		CardShade:       cardShade,
		Selected:        selected,
		Danger:          danger,
		Warning:         warning,
		Success:         success,
		Inverse:         text,
		InverseText:     bg,
		Scrim:           scrim,
		Scrollbar:       muted.Alpha(0.35),
		HoverAlpha:      hoverA,
		PressAlpha:      pressA,
		Radius:          6,
		Spacing:         4,
		FocusRingWidth:  2,
		FocusRingOffset: 1,
		ScrollbarWidth:  6,
	}
	return tok.Resolve()
}

func extremeFor(dark bool) ui.Color {
	if dark {
		return ui.RGB(255, 255, 255)
	}
	return ui.RGB(18, 18, 22)
}

func pickMuted(p Palette, bg, sheet, text ui.Color) ui.Color {
	var candidates []ui.Color
	if p.Dark {
		candidates = []ui.Color{p.LightForeground, p.DarkForeground, p.Muted}
	} else {
		candidates = []ui.Color{p.LightForeground, p.DarkForeground, p.Muted}
	}
	for _, c := range candidates {
		if c == ui.Transparent || c == text {
			continue
		}
		if contrastRatio(c, bg) >= 3.4 && contrastRatio(c, sheet) >= 3.4 {
			return c
		}
	}
	base := text.Mix(bg, 0.35)
	return ensureContrast(base, bg, sheet, text, 3.4)
}

func pickOnAccent(accent, bg, darker ui.Color) ui.Color {
	candidates := []ui.Color{ui.RGB(255, 255, 255), ui.Hex("#18181b")}
	if darker != ui.Transparent {
		candidates = append(candidates, darker)
	}
	if bg != ui.Transparent {
		candidates = append(candidates, bg)
	}
	best := candidates[0]
	bestRatio := contrastRatio(best, accent)
	for _, c := range candidates[1:] {
		if r := contrastRatio(c, accent); r > bestRatio {
			best, bestRatio = c, r
		}
	}
	return best
}

func ensureContrast(fg, bg, sheet, toward ui.Color, minRatio float64) ui.Color {
	if contrastRatio(fg, bg) >= minRatio && contrastRatio(fg, sheet) >= minRatio {
		return fg
	}
	for i := 1; i <= 20; i++ {
		c := fg.Mix(toward, float32(i)/20)
		if contrastRatio(c, bg) >= minRatio && contrastRatio(c, sheet) >= minRatio {
			return c
		}
	}
	return toward
}

func contrastRatio(a, b ui.Color) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func relativeLuminance(c ui.Color) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}
