package app

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/skin/omarchy"
)

// Changing the desktop skin recolors both windows and persists without touching the phone or playback.
func TestDesktopThemeSelection(t *testing.T) {
	oldSource := setThemeSource
	setThemeSource = func(mygo.ThemeSource) { t.Fatal("skin selection changed native appearance") }
	defer func() { setThemeSource = oldSource }()
	for _, dark := range []bool{false, true} {
		name := "light"
		if dark {
			name = "dark"
		}
		t.Run(name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.DesktopTheme, a.settings.MobileTheme = "milk", "system"
			a.settings.Appearance = name
			a.settings.path = filepath.Join(t.TempDir(), "settings.json")
			a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船", Duration: 200000}})
			a.pl.Hold(42 * time.Second)
			var mainTheme, settingsTheme ui.Theme
			main := ui.NewTesterWith(func(c *ui.Context) {
				a.view(c)
				mainTheme = *c.Theme()
			}, 1200, 800, ui.TesterOptions{Dark: dark})
			settings := ui.NewTesterWith(func(c *ui.Context) {
				a.settingsView(c)
				settingsTheme = *c.Theme()
			}, 760, 720, ui.TesterOptions{Dark: dark})
			for _, choice := range []struct{ label, id string }{{"原生主题", "native"}, {"奶蛙主题", "milk"}, {"原生主题", "native"}} {
				if err := settings.Click(choice.label); err != nil {
					t.Fatal(err)
				}
				settings.Frame()
				main.Frame()
				saved := loadSettingsFile(a.settings.path)
				if saved.DesktopTheme != choice.id || saved.MobileTheme != "system" || saved.Appearance != name {
					t.Fatalf("theme did not persist independently: %+v", saved)
				}
				base := ui.LightTheme()
				if dark {
					base = ui.DarkTheme()
				}
				for window, got := range map[string]ui.Theme{"main": mainTheme, "settings": settingsTheme} {
					want := *base
					if choice.id == "milk" {
						skin.Lookup("milk").Tokens(base).Apply(&want)
					}
					if got.Background != want.Background || got.Surface != want.Surface || got.Text != want.Text {
						t.Fatalf("%s window retained the previous skin", window)
					}
				}
				if a.pl.Current().ID != 7 || a.pl.Position() != 42*time.Second || !a.pl.Playing() {
					t.Fatal("skin selection changed playback")
				}
			}
		})
	}
}

// Appearance controls persist separately from the skin, which also follows live system light/dark changes.
func TestDesktopThemeAppearance(t *testing.T) {
	oldSource := setThemeSource
	var requested mygo.ThemeSource
	setThemeSource = func(source mygo.ThemeSource) { requested = source }
	defer func() { setThemeSource = oldSource }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.DesktopTheme, a.settings.MobileTheme = "milk", "system"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	var theme ui.Theme
	tt := ui.NewTester(func(c *ui.Context) {
		a.settingsView(c)
		theme = *c.Theme()
	}, 760, 720)
	for _, mode := range []struct {
		label, id string
		source    mygo.ThemeSource
	}{{"深色", "dark", mygo.ThemeDark}, {"浅色", "light", mygo.ThemeLight}, {"跟随系统", "system", mygo.ThemeSystem}} {
		if err := tt.Click(mode.label); err != nil {
			t.Fatal(err)
		}
		saved := loadSettingsFile(a.settings.path)
		if requested != mode.source {
			t.Fatalf("native appearance = %q, want %q", requested, mode.source)
		}
		if saved.Appearance != mode.id || saved.DesktopTheme != "milk" || saved.MobileTheme != "system" {
			t.Fatalf("appearance selection changed the skin or was not saved: %+v", saved)
		}
	}
	for _, dark := range []bool{true, false, true} {
		tt.SetDark(dark)
		base := ui.LightTheme()
		if dark {
			base = ui.DarkTheme()
		}
		want := skin.Lookup("milk").Tokens(base)
		if theme.Dark != dark || theme.Background != want.BG || theme.Text != want.Text {
			t.Fatal("MilkFrog did not follow the system appearance")
		}
	}
}

// The favorite entry and frog play button keep their navigation, click and keyboard actions.
func TestDesktopThemeControls(t *testing.T) {
	for _, skin := range []string{"milk", "system"} {
		t.Run(skin, func(t *testing.T) {
			a := phoneApp()
			a.settings.DesktopTheme = skin
			a.mine[0].SpecialType = 5
			a.playlists[catalogRef(30)].SpecialType = 5
			a.pl.SetLyrics(nil)
			out := audio.NewPlayer(&silence{})
			out.SetVolume(0)
			out.Play()
			a.pl.Attach(out)
			defer out.Close()
			current := a.pl.Current().ID
			tt := ui.NewTester(a.view, 1200, 800)
			if err := tt.Click(a.mine[0].Name); err != nil {
				t.Fatal(err)
			}
			if a.route != (route{page: pagePlaylist, ref: catalogRef(30)}) || a.pl.Current().ID != current {
				t.Fatal("favorite entry changed the queue or opened another page")
			}
			if err := tt.Click("播放/暂停"); err != nil {
				t.Fatal(err)
			}
			if a.pl.Playing() {
				t.Fatal("player bar button did not pause")
			}
			tt.Key(0, ui.KeySpace)
			if !a.pl.Playing() {
				t.Fatal("Space did not resume after focusing the play button")
			}
			if err := tt.Click("打开正在播放"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			tt.Frame()
			if err := tt.Click("播放/暂停"); err != nil {
				t.Fatal(err)
			}
			if !a.nowPlaying || a.pl.Playing() {
				t.Fatal("Now Playing button did not pause")
			}
		})
	}
}

// The liked songs show the artwork NetEase makes for them under the MilkFrog
// skin, as they do under the system one: the skin used to paint a flat heart
// over it, hiding the covers of the songs just liked.
func TestDesktopMilkFavoritePlaylistCover(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.DesktopTheme = "milk"
	const url = "fixture://liked"
	pl := &netease.Playlist{ID: 30, Name: "我喜欢的音乐", SpecialType: 5, CoverURL: url}
	pl.Creator.Nickname = "听歌的人"
	pl.Tracks = []netease.Track{{ID: 1, Name: "春日影", Duration: 200000}}
	a.playlists[catalogRef(pl.ID)] = pl
	a.route = route{page: pagePlaylist, ref: catalogRef(pl.ID)}
	cover := image.NewRGBA(image.Rect(0, 0, 240, 240))
	draw.Draw(cover, cover.Bounds(), image.NewUniform(color.RGBA{200, 24, 200, 255}), image.Point{}, draw.Src)
	a.art.art[netease.Sized(url, 600)] = &artwork{bmp: ui.NewBitmap(cover)}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	shot := tt.Image()
	own := 0
	for y := range 360 {
		for x := int(a.shell().SidebarWidth); x < int(a.shell().SidebarWidth)+360; x++ {
			r, g, b, _ := shot.At(x, y).RGBA()
			if r>>8 > 160 && g>>8 < 90 && b>>8 > 160 {
				own++
			}
		}
	}
	if own < 5000 {
		t.Fatalf("the liked playlist showed %d pixels of its own cover", own)
	}
}

// Render desktop layouts with shared phone artwork for light/dark, popover and native-skin visual review.
func TestDesktopMilkFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	for _, dark := range []bool{false, true} {
		mode := "light"
		if dark {
			mode = "dark"
		}
		for _, scene := range []string{"home", "charts", "playlist", "album", "artist", "daily", "fm", "settings", "volume", "nowplaying", "native"} {
			a := phoneArtwork()
			a.settings.DesktopTheme = "milk"
			view, width, height := a.view, 1200, 800
			switch scene {
			case "charts":
				a.open(route{page: pageCharts})
			case "playlist":
				a.playlists[catalogRef(30)].SpecialType = 5
				a.open(route{page: pagePlaylist, ref: catalogRef(30)})
			case "album":
				a.open(route{page: pageAlbum, ref: catalogRef(8)})
			case "artist":
				a.open(route{page: pageArtist, ref: catalogRef(7)})
			case "daily":
				a.open(route{page: pageDaily})
			case "fm":
				a.open(route{page: pageFM})
			case "settings":
				view, width, height = a.settingsView, 560, 720
			case "nowplaying":
				a.nowPlaying, a.npPane = true, paneLyrics
			case "native":
				a.settings.DesktopTheme = "system"
			}
			tt := ui.NewTesterWith(view, width, height, ui.TesterOptions{Dark: dark})
			tt.Advance(time.Second)
			tt.Frame()
			if scene == "volume" {
				tt.Click("音量")
				tt.Advance(time.Second)
				tt.Frame()
			}
			f, err := os.Create(filepath.Join(dir, "desktop-"+mode+"-"+scene+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Selecting the Omarchy skin applies its palette, persists it, and honors ReduceTransparency.
func TestOmarchySkinSelectionAndReduceTransparency(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.DesktopTheme = "milk"
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	var got ui.Theme
	tt := ui.NewTesterWith(func(c *ui.Context) {
		a.settingsView(c)
		got = *c.Theme()
	}, 760, 720, ui.TesterOptions{Dark: true})
	tt.Frame()
	if err := tt.Click("Omarchy主题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if saved := loadSettingsFile(a.settings.path); saved.DesktopTheme != "omarchy" {
		t.Fatalf("saved DesktopTheme = %q, want omarchy", saved.DesktopTheme)
	}
	want := skin.Lookup("omarchy").Tokens(ui.DarkTheme())
	if got.Accent != want.Accent || got.Text != want.Text {
		t.Fatalf("theme accent/text = %v/%v, want %v/%v", got.Accent, got.Text, want.Accent, want.Text)
	}
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	tt.Frame()
	if got.Background.A != 255 {
		t.Fatalf("ReduceTransparency left translucent background alpha %d", got.Background.A)
	}
}

// Render Omarchy theme switching and font-size scaling frames for README visual review.
func TestOmarchyReadmeFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	save := func(name string, img image.Image) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, img)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	withTheme := func(colorsTOML string, fn func()) {
		root := t.TempDir()
		themeDir := filepath.Join(root, "current", "theme")
		togglesDir := filepath.Join(root, "toggles", "hypr")
		if err := os.MkdirAll(themeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(togglesDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(themeDir, "colors.toml"), []byte(colorsTOML), 0o644); err != nil {
			t.Fatal(err)
		}
		defer omarchy.UsePathsForTest(filepath.Join(root, "current"), togglesDir)()
		fn()
	}

	everforest := `mode = "dark"
accent = "#7fbbb3"
selection = "#3d484d"
muted = "#475258"
background = "#2d353b"
dark_background = "#21272c"
darker_background = "#181d20"
lighter_background = "#343f44"
foreground = "#d3c6aa"
dark_foreground = "#4f585e"
light_foreground = "#9da9a0"
red = "#e67e80"
yellow = "#dbbc7f"
orange = "#e09d7f"
green = "#a7c080"
blue = "#7fbbb3"
`
	catppuccinLatte := `mode = "light"
accent = "#1e66f5"
selection = "#ccd0da"
muted = "#acb0be"
background = "#eff1f5"
dark_background = "#e3e4e8"
darker_background = "#d7d8dc"
lighter_background = "#dce0e8"
foreground = "#4c4f69"
dark_foreground = "#9ca0b0"
light_foreground = "#5c5f77"
red = "#d20f39"
yellow = "#df8e1d"
orange = "#d84e2b"
green = "#40a02b"
blue = "#1e66f5"
`

	withTheme(everforest, func() {
		a := phoneArtwork()
		a.settings.DesktopTheme = omarchy.ID
		tt := ui.NewTesterWith(a.view, 1180, 760, ui.TesterOptions{Dark: true})
		tt.Advance(time.Second)
		tt.Frame()
		save("omarchy-everforest-raw.png", tt.Image())

		s := newTestApp()
		s.settings = defaultSettings()
		s.settings.DesktopTheme = omarchy.ID
		s.settingsSection = settingsAppearance
		stt := ui.NewTesterWith(s.settingsView, 760, 560, ui.TesterOptions{Dark: true})
		stt.Frame()
		save("omarchy-settings-appearance-raw.png", stt.Image())

		for _, tc := range []struct {
			file      string
			textScale float32
			fontScale float64
		}{
			{"font-size-100-raw.png", 1, 0},
			{"font-size-136-raw.png", 1.3636, 0},
			{"font-size-150-raw.png", 1, 1.5},
		} {
			fa := newTestApp()
			fa.settings = defaultSettings()
			fa.settings.DesktopTheme = omarchy.ID
			fa.settings.FontScale = tc.fontScale
			fa.settingsSection = settingsFont
			ftt := ui.NewTesterWith(fa.settingsView, 760, 520, ui.TesterOptions{
				Dark:        true,
				Preferences: ui.Preferences{TextScale: tc.textScale},
			})
			ftt.Frame()
			save(tc.file, ftt.Image())
		}
	})

	withTheme(catppuccinLatte, func() {
		a := phoneArtwork()
		a.settings.DesktopTheme = omarchy.ID
		tt := ui.NewTesterWith(a.view, 1180, 760, ui.TesterOptions{Dark: false})
		tt.Advance(time.Second)
		tt.Frame()
		save("omarchy-catppuccin-latte-raw.png", tt.Image())
	})
}
