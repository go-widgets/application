// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
)

// fixedScheme is a ColorScheme that never changes: an app's own preference.
type fixedScheme bool

func (s fixedScheme) Dark() bool              { return bool(s) }
func (s fixedScheme) Watch(func(bool)) func() { return func() {} }

// Opening a window does not repeat an unchanged system reading over what the
// app's own ColorScheme has recorded since.
func TestSecondWindowKeepsTheAppsPreference(t *testing.T) {
	mgr := defaultThemeManager()
	runThemed(t, mgr, false, func(*themedParent) {
		mgr.Follow(fixedScheme(true))
		defer mgr.Close()
		app := newThemedApp()
		w, err := OpenWindow(WindowConfig{}, app)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		if !mgr.Dark() || !app.dark() {
			t.Fatal("opening a window overwrote the app's dark with the system's unchanged light")
		}
	})
}

// readingApp reads Config.Theme in Frame and is no ThemeSink.
type readingApp struct{ plainHandler }

func (*readingApp) DamageRects() []toolkit.Rect { return []toolkit.Rect{{W: 1, H: 1}} }

// A second window that only reads the supplied manager is repainted, whole.
func TestSecondWindowThatOnlyReadsTheThemeIsRepaintedWhole(t *testing.T) {
	mgr := defaultThemeManager()
	runThemed(t, mgr, false, func(parent *themedParent) {
		w, err := OpenWindow(WindowConfig{}, &readingApp{})
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		s := parent.root.(*toolkit.Surface)
		frame(s)
		before := parent.child.painted()
		mgr.SetMode(toolkit.ThemeDark)
		if parent.child.painted() <= before {
			t.Fatal("no frame was asked for")
		}
		frame(s)
		if d := s.Damage(); d != nil {
			t.Fatalf("the restyled frame presented only %v", d)
		}
	})
}

// measuringApp notes whether it was asked to measure itself without a theme.
type measuringApp struct {
	*themedApp
	asked, unthemed bool
}

func (a *measuringApp) PreferredHeight(float64) float64 {
	a.asked = true
	a.unthemed = a.unthemed || a.theme == nil
	return 120
}

func TestSecondWindowHasItsThemeBeforeItIsMeasured(t *testing.T) {
	runThemed(t, defaultThemeManager(), false, func(*themedParent) {
		app := &measuringApp{themedApp: newThemedApp()}
		w, err := OpenWindow(WindowConfig{Width: 100, FitHeight: true}, app)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		if !app.asked || app.unthemed {
			t.Fatalf("asked=%v, without a theme=%v", app.asked, app.unthemed)
		}
	})
}

// A change already being notified when the window goes does not reach it.
func TestThemeChangeRacingAWindowCloseAsksNoFrame(t *testing.T) {
	mgr := defaultThemeManager()
	runThemed(t, mgr, false, func(parent *themedParent) {
		var w *Window
		// Subscribed before the window's own, so it runs first in the same
		// notification, after the list of subscribers was taken.
		unsubscribe := mgr.OnChange(func() { _ = w.Close() })
		defer unsubscribe()
		var err error
		if w, err = OpenWindow(WindowConfig{}, &gatedThemedApp{newThemedApp()}); err != nil {
			t.Fatal(err)
		}
		// The clock is idle for 250 ms, so any frame asked here is the theme's.
		before := parent.child.painted()
		mgr.SetMode(toolkit.ThemeDark)
		if parent.child.painted() != before {
			t.Fatal("a closed window was asked for a frame")
		}
	})
}

// fontCounter counts how often the system font is read.
type fontCounter struct {
	*themedWindow
	fonts int
}

func (w *fontCounter) SystemFontTTF() ([]byte, error) { w.fonts++; return nil, errNoFont{} }

// The system font is around 8 MB: it is read only for an AppearanceSink.
func TestThemeAloneReadsNoFont(t *testing.T) {
	for name, c := range map[string]struct {
		h     Handler
		fonts int
	}{
		"theme only":      {newThemedApp(), 0},
		"appearance sink": {&recorder{}, 1},
	} {
		win := &fontCounter{themedWindow: newThemedWindow(false, nil)}
		p := newThemedPump(win, c.h, &themeShare{mgr: defaultThemeManager(), supplied: true})
		p.start()
		if win.fonts != c.fonts {
			t.Errorf("%s: the font was read %d times, want %d", name, win.fonts, c.fonts)
		}
	}
}

// shortApp can hand over a buffer too short to be presented.
type shortApp struct {
	*themedApp
	short bool
}

func (a *shortApp) Frame() ([]byte, int, int, bool) {
	buf, w, h, ok := a.themedApp.Frame()
	if a.short {
		buf = buf[:4]
	}
	return buf, w, h, ok
}

// A restyle whose frame is dropped is still owed a whole present.
func TestRestyleSurvivesADroppedFrame(t *testing.T) {
	mgr := defaultThemeManager()
	app := &shortApp{themedApp: newThemedApp()}
	win := newThemedWindow(false, func(s *toolkit.Surface) {
		s.SetBounds(toolkit.Rect{W: 80, H: 54})
		p := painter.NewPixelPainter(make([]byte, 80*54*4), 80, 54)
		render := func() []toolkit.Rect { return s.RenderDamaged(p, nil) }
		render()
		mgr.SetMode(toolkit.ThemeDark)
		app.short = true
		if d := render(); d != nil {
			t.Fatalf("a short buffer presented %v", d)
		}
		app.short = false
		if d := render(); len(d) != 1 || d[0].W != 80 || d[0].H != 54 {
			t.Fatalf("after the dropped restyle frame only %v was presented", d)
		}
		if d := render(); len(d) != 1 || d[0].W != 1 {
			t.Fatalf("an ordinary frame presented %v", d)
		}
	})
	withWindow(t, win, false)
	if err := run(Config{Theme: mgr}, app, nil, nil); err != nil {
		t.Fatal(err)
	}
}
