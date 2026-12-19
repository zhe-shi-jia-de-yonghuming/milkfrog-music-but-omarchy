package omarchy

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// ID is the value the settings hold for the Omarchy skin.
const ID = "omarchy"

type statePaths struct {
	stateDir   string
	configDir  string
	togglesDir string
}

func defaultPaths() statePaths {
	home, _ := os.UserHomeDir()
	stateHome := os.Getenv("XDG_STATE_HOME")
	if stateHome == "" && home != "" {
		stateHome = filepath.Join(home, ".local", "state")
	}
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" && home != "" {
		configHome = filepath.Join(home, ".config")
	}
	return statePaths{
		stateDir:   filepath.Join(stateHome, "omarchy", "current"),
		configDir:  filepath.Join(configHome, "omarchy", "current"),
		togglesDir: filepath.Join(stateHome, "omarchy", "toggles", "hypr"),
	}
}

func themeDirFrom(p statePaths) string {
	for _, base := range []string{p.stateDir, p.configDir} {
		if base == "" {
			continue
		}
		dir := filepath.Join(base, "theme")
		if _, err := os.Stat(filepath.Join(dir, "colors.toml")); err == nil {
			return dir
		}
	}
	return ""
}

// Fallback palettes used when Omarchy is not installed (or when an appearance
// opposite to the live Omarchy theme is explicitly requested).
var (
	fallbackDarkPalette = Palette{
		Mode:              "dark",
		Dark:              true,
		Accent:            ui.Hex("#7fbbb3"),
		Selection:         ui.Hex("#3d484d"),
		Muted:             ui.Hex("#475258"),
		Background:        ui.Hex("#2d353b"),
		DarkBackground:    ui.Hex("#21272c"),
		DarkerBackground:  ui.Hex("#181d20"),
		LighterBackground: ui.Hex("#343f44"),
		Foreground:        ui.Hex("#d3c6aa"),
		DarkForeground:    ui.Hex("#4f585e"),
		LightForeground:   ui.Hex("#9da9a0"),
		Red:               ui.Hex("#e67e80"),
		Yellow:            ui.Hex("#dbbc7f"),
		Orange:            ui.Hex("#e09d7f"),
		Green:             ui.Hex("#a7c080"),
		Blue:              ui.Hex("#7fbbb3"),
	}
	fallbackLightPalette = Palette{
		Mode:              "light",
		Dark:              false,
		Accent:            ui.Hex("#1e66f5"),
		Selection:         ui.Hex("#ccd0da"),
		Muted:             ui.Hex("#acb0be"),
		Background:        ui.Hex("#eff1f5"),
		DarkBackground:    ui.Hex("#e3e4e8"),
		DarkerBackground:  ui.Hex("#d7d8dc"),
		LighterBackground: ui.Hex("#dce0e8"),
		Foreground:        ui.Hex("#4c4f69"),
		DarkForeground:    ui.Hex("#9ca0b0"),
		LightForeground:   ui.Hex("#5c5f77"),
		Red:               ui.Hex("#d20f39"),
		Yellow:            ui.Hex("#df8e1d"),
		Orange:            ui.Hex("#d84e2b"),
		Green:             ui.Hex("#40a02b"),
		Blue:              ui.Hex("#1e66f5"),
	}
	staticLight = BuildTokens(fallbackLightPalette, ModeOpaque, 0, 1)
	staticDark  = BuildTokens(fallbackDarkPalette, ModeOpaque, 0, 1)
)

type liveState struct {
	mu                sync.RWMutex
	paths             statePaths
	hasLive           bool
	palette           Palette
	mode              TransparencyMode
	shellAlpha        float32
	hyprActiveOpacity float32
	tokens            skin.Tokens
}

var live = &liveState{
	paths:             defaultPaths(),
	hyprActiveOpacity: 1,
}

// loadFromDisk reads colors.toml, shell.toml, transparency toggles, and Hyprland opacity.
func (s *liveState) reload() bool {
	s.mu.RLock()
	paths := s.paths
	s.mu.RUnlock()

	dir := themeDirFrom(paths)
	mode := readTransparencyMode(paths.togglesDir)
	hyprOpacity := readHyprActiveOpacity()

	var (
		hasLive    bool
		pal        Palette
		shellAlpha float32
		tok        skin.Tokens
	)
	if dir != "" {
		if data, err := os.ReadFile(filepath.Join(dir, "colors.toml")); err == nil {
			_, lightErr := os.Stat(filepath.Join(dir, "light.mode"))
			if parsed, ok := parseColorsTOML(data, lightErr == nil); ok {
				pal = parsed
				hasLive = true
				if sh, err := os.ReadFile(filepath.Join(dir, "shell.toml")); err == nil {
					shellAlpha = parseShellAlpha(sh)
				}
				tok = BuildTokens(pal, mode, shellAlpha, hyprOpacity)
			}
		}
	}

	s.mu.Lock()
	changed := s.hasLive != hasLive || s.palette != pal || s.mode != mode || s.shellAlpha != shellAlpha || s.hyprActiveOpacity != hyprOpacity
	s.hasLive = hasLive
	s.palette = pal
	s.mode = mode
	s.shellAlpha = shellAlpha
	s.hyprActiveOpacity = hyprOpacity
	s.tokens = tok
	s.mu.Unlock()
	return changed
}

func (s *liveState) resolveTokens(t *ui.Theme) skin.Tokens {
	s.mu.RLock()
	hasLive := s.hasLive
	pal := s.palette
	mode := s.mode
	shellAlpha := s.shellAlpha
	hyprOpacity := s.hyprActiveOpacity
	tok := s.tokens
	s.mu.RUnlock()

	wantDark := t == nil || t.Dark
	if !hasLive {
		if wantDark {
			return staticDark
		}
		return staticLight
	}
	if tok.Dark == wantDark {
		return tok
	}
	// When the caller explicitly asks for the opposite appearance of the live
	// Omarchy theme (for example light/dark previews or forced appearance),
	// keep the live accent and transparency mode on a matching base palette.
	base := fallbackLightPalette
	if wantDark {
		base = fallbackDarkPalette
	}
	if pal.Accent != ui.Transparent {
		base.Accent = pal.Accent
	}
	return BuildTokens(base, mode, shellAlpha, hyprOpacity)
}

// Available reports whether an Omarchy theme is present on this machine.
func Available() bool {
	live.mu.RLock()
	ok := live.hasLive
	live.mu.RUnlock()
	return ok
}

// UsePathsForTest temporarily switches the Omarchy state and toggle directories,
// reloads the live palette, and returns a cleanup function that restores the original paths.
func UsePathsForTest(stateDir, togglesDir string) func() {
	live.mu.Lock()
	oldPaths := live.paths
	live.paths = statePaths{stateDir: stateDir, togglesDir: togglesDir}
	live.mu.Unlock()
	live.reload()
	return func() {
		live.mu.Lock()
		live.paths = oldPaths
		live.mu.Unlock()
		live.reload()
	}
}

func init() {
	live.reload()
	skin.Register(skin.Skin{
		ID:                     ID,
		Name:                   "Omarchy",
		Hint:                   "系统主题 · 透明",
		WantsTransparentWindow: live.hasLive,
		ResolveTokens:          live.resolveTokens,
		Shell: skin.Shell{
			Window:         "light-dark(#eff1f5, #2d353b)",
			SettingsWindow: "light-dark(#eff1f5, #2d353b)",
		},
		Light: staticLight,
		Dark:  staticDark,
	})
	skin.RegisterWatcher(startWatcher)
}
