package omarchy

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Parsing Omarchy colors.toml handles quoted, bare, commented, and legacy light.mode palettes.
func TestParseColorsTOML(t *testing.T) {
	everforest := `
# Everforest dark
mode = "dark"
accent = "#7fbbb3" # teal
selection = '#3d484d'
background = #2d353b
dark_background = "#21272c"
foreground = "#d3c6aa"
light_foreground = "#9da9a0"
red = "#e67e80"
green = "#a7c080"
yellow = "#dbbc7f"
`
	p, ok := parseColorsTOML([]byte(everforest), false)
	if !ok {
		t.Fatal("failed to parse Everforest colors.toml")
	}
	if !p.Dark || p.Background != ui.Hex("#2d353b") || p.Accent != ui.Hex("#7fbbb3") || p.Selection != ui.Hex("#3d484d") {
		t.Fatalf("unexpected dark palette: %+v", p)
	}

	// Omitting mode falls back to legacy light.mode marker or background luminance.
	lightBare := "background = #eff1f5\nforeground = #4c4f69\naccent = #1e66f5\n"
	lp, ok := parseColorsTOML([]byte(lightBare), true)
	if !ok || lp.Dark {
		t.Fatalf("expected light palette from light.mode marker, got %+v (ok=%v)", lp, ok)
	}
	lpLum, ok := parseColorsTOML([]byte(lightBare), false)
	if !ok || lpLum.Dark {
		t.Fatalf("expected light palette from background luminance, got %+v (ok=%v)", lpLum, ok)
	}
}

// Building tokens enforces legible contrast across themes and maps Omarchy transparency modes without double-fading.
func TestBuildTokensContrastAndAlphas(t *testing.T) {
	palettes := []struct {
		name string
		p    Palette
	}{
		{"dark-everforest", fallbackDarkPalette},
		{"light-latte", fallbackLightPalette},
		{"bright-yellow-accent", Palette{
			Dark: true, Background: ui.Hex("#1a1b26"), Foreground: ui.Hex("#c0caf5"),
			Muted: ui.Hex("#24283b"), Accent: ui.Hex("#ffd60a"),
		}},
	}
	for _, tc := range palettes {
		tok := BuildTokens(tc.p, ModeTransparent, 0, 1)
		if r := contrastRatio(tok.Text, tok.BG); r < 4.5 {
			t.Errorf("%s: text/bg contrast %.2f < 4.5", tc.name, r)
		}
		if r := contrastRatio(tok.Muted, tok.BG); r < 3.0 {
			t.Errorf("%s: muted/bg contrast %.2f < 3.0", tc.name, r)
		}
		if r := contrastRatio(tok.OnAccent, tok.Accent); r < 3.0 {
			t.Errorf("%s: onAccent/accent contrast %.2f < 3.0", tc.name, r)
		}
		if r := contrastRatio(tok.Focus, tok.BG); r < 3.0 {
			t.Errorf("%s: focus/bg contrast %.2f < 3.0", tc.name, r)
		}
		if tok.Text.A != 255 || tok.Accent.A != 255 {
			t.Errorf("%s: text and accent should remain opaque, got A=%d/%d", tc.name, tok.Text.A, tok.Accent.A)
		}
		if tok.BG.A >= 255 || tok.Sidebar.A >= tok.BG.A {
			t.Errorf("%s: transparent mode should give translucent BG (%d) and more translucent Sidebar (%d)", tc.name, tok.BG.A, tok.Sidebar.A)
		}
	}

	opaque := BuildTokens(fallbackDarkPalette, ModeOpaque, 0, 1)
	if opaque.BG.A != 255 || opaque.Sidebar.A != 255 || opaque.Sheet.A != 255 {
		t.Fatalf("opaque mode left translucent surfaces: BG=%d Sidebar=%d Sheet=%d", opaque.BG.A, opaque.Sidebar.A, opaque.Sheet.A)
	}

	shellA := parseShellAlpha([]byte("[bar]\nbackground-alpha = 0.82\n[launcher]\nbackground-alpha = 0.95\n"))
	if shellA < 0.81 || shellA > 0.83 {
		t.Fatalf("shellAlpha = %v, want 0.82", shellA)
	}
	customAlpha := BuildTokens(fallbackDarkPalette, ModeTransparent, shellA, 1)
	if want := ui.RGB(0, 0, 0).Alpha(shellA).A; customAlpha.BG.A != want {
		t.Fatalf("shell alpha BG.A = %d, want %d", customAlpha.BG.A, want)
	}

	// When Hyprland already fades windows via active_opacity, keep surface alpha high to avoid double-dimming.
	hyprFaded := BuildTokens(fallbackDarkPalette, ModeTransparent, 0, 0.88)
	if hyprFaded.BG.A <= BuildTokens(fallbackDarkPalette, ModeTransparent, 0, 1).BG.A {
		t.Fatalf("hypr active_opacity did not soften surface transparency: %d", hyprFaded.BG.A)
	}
}

// The Linux watcher reacts to colors.toml and transparency toggle changes without polling.
func TestWatchStateReactsToThemeAndTransparencyChanges(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("inotify watcher is Linux-only")
	}
	root := t.TempDir()
	themeDir := filepath.Join(root, "current", "theme")
	togglesDir := filepath.Join(root, "toggles", "hypr")
	if err := os.MkdirAll(themeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(togglesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	colorsPath := filepath.Join(themeDir, "colors.toml")
	darkColors := "mode = \"dark\"\nbackground = \"#2d353b\"\nforeground = \"#d3c6aa\"\naccent = \"#7fbbb3\"\n"
	if err := os.WriteFile(colorsPath, []byte(darkColors), 0o644); err != nil {
		t.Fatal(err)
	}

	st := &liveState{
		paths: statePaths{
			stateDir:   filepath.Join(root, "current"),
			togglesDir: togglesDir,
		},
		hyprActiveOpacity: 1,
	}
	st.reload()
	if got := st.resolveTokens(ui.DarkTheme()); got.BG.R != 0x2d || got.BG.A >= 255 {
		t.Fatalf("initial tokens = %+v, want dark translucent #2d353b", got.BG)
	}

	changed := make(chan struct{}, 8)
	stop := watchState(st, func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	defer stop()

	waitChange := func(what string) {
		t.Helper()
		select {
		case <-changed:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %s", what)
		}
	}

	// Switch to a light theme.
	lightColors := "mode = \"light\"\nbackground = \"#eff1f5\"\nforeground = \"#4c4f69\"\naccent = \"#1e66f5\"\n"
	if err := os.WriteFile(colorsPath, []byte(lightColors), 0o644); err != nil {
		t.Fatal(err)
	}
	waitChange("colors.toml update")
	if got := st.resolveTokens(ui.LightTheme()); got.Dark || got.BG.R != 0xef || got.Accent != ui.Hex("#1e66f5") {
		t.Fatalf("updated light tokens = %+v", got)
	}

	// Toggle opaque mode on.
	opaqueFile := filepath.Join(togglesDir, "window-opaque.lua")
	if err := os.WriteFile(opaqueFile, []byte("-- opaque\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitChange("window-opaque.lua creation")
	if got := st.resolveTokens(ui.LightTheme()); got.BG.A != 255 || got.Sidebar.A != 255 {
		t.Fatalf("opaque toggle did not make surfaces solid: BG.A=%d Sidebar.A=%d", got.BG.A, got.Sidebar.A)
	}

	// Switch from opaque to glassy.
	_ = os.Remove(opaqueFile)
	if err := os.WriteFile(filepath.Join(togglesDir, "window-glassy.lua"), []byte("-- glassy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitChange("window-glassy.lua creation")
	if got := st.resolveTokens(ui.LightTheme()); got.BG.A >= 255 || got.Sidebar.A >= got.BG.A {
		t.Fatalf("glassy toggle did not restore translucency: BG.A=%d Sidebar.A=%d", got.BG.A, got.Sidebar.A)
	}
}
