// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import (
	"bytes"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/toolkit"
	gw "github.com/go-widgets/window"
)

// themedApp is a ThemeSink drawing a real toolkit widget, which it builds once.
type themedApp struct {
	plainHandler
	list   *toolkit.ListBox
	theme  *toolkit.Theme
	themes int
	buf    []byte
}

func newThemedApp() *themedApp {
	a := &themedApp{list: toolkit.NewListBox([]string{"one", "two", "three", "four", "five", "six"}), buf: make([]byte, 80*54*4)}
	a.list.SetBounds(toolkit.Rect{W: 80, H: 54})
	return a
}

func (a *themedApp) UseTheme(t *toolkit.Theme) { a.theme = t; a.themes++ }

func (a *themedApp) Frame() ([]byte, int, int, bool) {
	clear(a.buf) // the list blends over what is there
	a.list.Draw(painter.NewPixelPainter(a.buf, 80, 54), a.theme)
	return a.buf, 80, 54, true
}

// DamageRects always claims that one corner is all that moved.
func (a *themedApp) DamageRects() []toolkit.Rect { return []toolkit.Rect{{W: 1, H: 1}} }

func (a *themedApp) dark() bool {
	family, _ := toolkit.ThemeFamilyNamed("default")
	return a.theme.Background == family.Dark().Background
}

// themedWindow is a window that reports an appearance a test can change and
// counts the frames asked of it. script, when set, is its event loop.
type themedWindow struct {
	*fakeWindow
	mu       sync.Mutex
	ap       gw.Appearance
	repaints int
	script   func(*toolkit.Surface)
}

func (w *themedWindow) Appearance() gw.Appearance {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.ap
}
func (w *themedWindow) SystemFontTTF() ([]byte, error) { return nil, errNoFont{} }
func (w *themedWindow) setDark(d bool)                 { w.mu.Lock(); w.ap.Dark = d; w.mu.Unlock() }
func (w *themedWindow) Repaint()                       { w.mu.Lock(); w.repaints++; w.mu.Unlock() }
func (w *themedWindow) asked() int                     { w.mu.Lock(); defer w.mu.Unlock(); return w.repaints }

func (w *themedWindow) Run(root toolkit.Widget) error {
	w.script(root.(*toolkit.Surface))
	return nil
}

func newThemedWindow(dark bool, script func(*toolkit.Surface)) *themedWindow {
	return &themedWindow{fakeWindow: newFakeWindow(true), ap: gw.Appearance{Dark: dark}, script: script}
}

func frame(s *toolkit.Surface) {
	s.SetBounds(toolkit.Rect{W: 80, H: 54})
	s.Frame()
}

// TestRunFollowsTheSystemTheme: dark before the first frame, both switches
// live, on the same widgets, presented whole -- with nothing but UseTheme.
func TestRunFollowsTheSystemTheme(t *testing.T) {
	app := newThemedApp()
	app.list.Selected().Set(4)
	app.list.ScrollTo(3)
	app.list.SetFocused(true)
	list, scroll := app.list, app.list.ScrollRow().Get()

	var w *themedWindow
	w = newThemedWindow(true, func(s *toolkit.Surface) {
		if app.themes != 1 || !app.dark() {
			t.Fatalf("before the first frame: %d themes, want one, dark", app.themes)
		}
		frame(s)
		darkPixels := bytes.Clone(app.buf)
		if app.themes != 1 || len(s.Damage()) != 1 {
			t.Fatalf("an ordinary frame: %d themes, damage %v", app.themes, s.Damage())
		}
		for i, dark := range []bool{false, true} {
			w.setDark(dark)
			frame(s)
			if app.themes != i+2 || app.dark() != dark {
				t.Fatalf("after the switch to dark=%v: %d themes, dark=%v", dark, app.themes, app.dark())
			}
			if d := s.Damage(); d != nil {
				t.Fatalf("a restyled frame presented only %v", d)
			}
			if bytes.Equal(app.buf, darkPixels) != dark {
				t.Fatalf("dark=%v: the pixels did not follow", dark)
			}
		}
		if w.asked() == 0 {
			t.Error("no frame was asked for on a theme change")
		}
	})
	withWindow(t, w, false)
	if err := run(Config{}, app, nil, nil); err != nil {
		t.Fatal(err)
	}
	if app.list != list || list.Selected().Get() != 4 || list.ScrollRow().Get() != scroll || !list.Focused() {
		t.Error("switching the theme lost the widget's state")
	}
	if currentTheme() != nil {
		t.Error("run left its manager behind")
	}
}

// TestRunForcedModes: Light and Dark ignore the system, System returns to it,
// and SetMode from another goroutine only reaches the handler in a frame.
func TestRunForcedModes(t *testing.T) {
	mgr := defaultThemeManager()
	mgr.SetMode(toolkit.ThemeLight)
	app := newThemedApp()
	var w *themedWindow
	w = newThemedWindow(true, func(s *toolkit.Surface) {
		frame(s)
		if app.dark() || mgr.Dark() {
			t.Fatal("forced light followed a dark system")
		}
		set := func(m toolkit.ThemeMode, wantDark bool) {
			t.Helper()
			themes, asked := app.themes, w.asked()
			done := make(chan struct{})
			go func() { defer close(done); mgr.SetMode(m) }()
			<-done
			if app.themes != themes {
				t.Fatal("UseTheme ran on SetMode's goroutine")
			}
			if w.asked() == asked {
				t.Fatal("SetMode asked for no frame")
			}
			frame(s)
			if app.themes != themes+1 || app.dark() != wantDark {
				t.Fatalf("mode %v: dark=%v, want %v", m, app.dark(), wantDark)
			}
		}
		set(toolkit.ThemeDark, true)
		w.setDark(false)
		themes := app.themes
		frame(s)
		if app.themes != themes || !app.dark() {
			t.Fatal("forced dark followed the system")
		}
		set(toolkit.ThemeSystem, false)
	})
	withWindow(t, w, false)
	if err := run(Config{Theme: mgr}, app, nil, nil); err != nil {
		t.Fatal(err)
	}
	themes, asked := app.themes, w.asked()
	mgr.SetMode(toolkit.ThemeDark)
	if app.themes != themes || w.asked() != asked {
		t.Error("the manager still reaches a window that is gone")
	}
}

// A supplied manager is kept told even when the handler only reads it.
func TestRunFeedsASuppliedManagerWithoutASink(t *testing.T) {
	mgr := defaultThemeManager()
	w := newThemedWindow(true, func(s *toolkit.Surface) {
		if !mgr.Dark() {
			t.Error("the manager was not told the system is dark")
		}
	})
	withWindow(t, w, false)
	if err := run(Config{Theme: mgr}, &plainHandler{}, nil, nil); err != nil {
		t.Fatal(err)
	}
}

// An AppearanceSink keeps what it was sent before, and an accent change does
// not overwrite a preference the app recorded itself.
func TestThemePumpLeavesAppearanceSinksAlone(t *testing.T) {
	mgr := defaultThemeManager()
	win := &fakeAppearance{}
	h := &recorder{}
	p := newThemedPump(win, h, &themeShare{mgr: mgr, supplied: true})
	p.start()
	p.theme.start()
	defer p.theme.close()
	mgr.SetSystemDark(true) // the app's own ColorScheme
	win.ap.HasAccent = true
	p.poll()
	if len(h.appear) != 2 || !mgr.Dark() {
		t.Fatalf("pushes=%d dark=%v, want 2 and the app's dark kept", len(h.appear), mgr.Dark())
	}
}

// Where the back-end cannot report the look (Android), System is
// light and the forced modes still work.
func TestThemeWithoutAnAppearanceReader(t *testing.T) {
	mgr := defaultThemeManager()
	app := newThemedApp()
	p := newThemedPump(nopBackend{}, app, &themeShare{mgr: mgr})
	p.start()
	p.theme.start()
	defer p.theme.close()
	if app.themes != 1 || app.dark() {
		t.Fatalf("themes=%d, want one, light", app.themes)
	}
	mgr.SetMode(toolkit.ThemeDark)
	p.poll()
	p.theme.poll()
	if app.themes != 2 || !app.dark() {
		t.Fatal("forced dark did not arrive")
	}
}

// A second window follows too, under the gated loop, and lets go when closed.
func TestSecondWindowFollowsTheTheme(t *testing.T) {
	mgr := defaultThemeManager()
	runThemed(t, mgr, true, func(parent *themedParent) {
		secondWindowFollows(t, mgr, parent)
	})
}

// runThemed runs a main window whose handler knows nothing of themes, and script
// as its loop, so what a second window gets is what Run wired.
func runThemed(t *testing.T, mgr *toolkit.ThemeManager, dark bool, script func(*themedParent)) {
	t.Helper()
	parent := &themedParent{childParent: childParent{fakeWindow: newFakeWindow(true)}, script: script}
	parent.ap.Dark = dark
	withWindow(t, parent, false)
	if err := run(Config{Theme: mgr}, &plainHandler{}, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func secondWindowFollows(t *testing.T, mgr *toolkit.ThemeManager, parent *themedParent) {
	app := &gatedThemedApp{themedApp: newThemedApp()}
	w, err := OpenWindow(WindowConfig{}, app)
	if err != nil {
		t.Fatal(err)
	}
	s := parent.root.(*toolkit.Surface)
	if app.themes != 1 || !app.dark() {
		t.Fatalf("themes=%d before the first frame, want one, dark", app.themes)
	}
	before := parent.child.painted()
	mgr.SetMode(toolkit.ThemeLight)
	// The idle heartbeat is 250 ms: the request must not wait for it.
	if parent.child.painted() <= before {
		t.Fatal("SetMode asked the second window for no frame")
	}
	frame(s)
	if app.themes != 2 || app.dark() {
		t.Fatal("the second window did not turn light")
	}
	mgr.SetMode(toolkit.ThemeSystem)
	parent.ap.Dark = false
	frame(s)
	if app.dark() {
		t.Fatal("the second window did not follow the system")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond) // the clock sees stop
	after := parent.child.painted()
	mgr.SetMode(toolkit.ThemeDark)
	if parent.child.painted() != after {
		t.Fatal("a closed window is still subscribed")
	}
}

func TestSecondWindowThatFailsToOpenUnsubscribes(t *testing.T) {
	mgr := defaultThemeManager()
	setCurrentTheme(&themeShare{mgr: mgr})
	defer setCurrentTheme(nil)
	boom := errors.New("boom")
	parent := &childParent{fakeWindow: newFakeWindow(true), err: boom}
	withCurrent(t, parent)
	app := newThemedApp()
	if _, err := OpenWindow(WindowConfig{}, app); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	mgr.SetMode(toolkit.ThemeDark)
	// A change is handed over in a frame: one is drawn, so that a subscription
	// left behind would show.
	frame(parent.root.(*toolkit.Surface))
	if !slices.Equal([]int{app.themes}, []int{1}) {
		t.Fatalf("themes = %d, want only the first", app.themes)
	}
}

// themedParent is a main window that reports an appearance and opens children.
type themedParent struct {
	childParent
	ap     gw.Appearance
	script func(*themedParent)
	main   *toolkit.Surface
}

func (p *themedParent) Run(root toolkit.Widget) error {
	p.main = root.(*toolkit.Surface)
	p.script(p)
	return nil
}

func (p *themedParent) Appearance() gw.Appearance      { return p.ap }
func (p *themedParent) SystemFontTTF() ([]byte, error) { return nil, errNoFont{} }

// gatedThemedApp never needs a present, so only the heartbeat would repaint it.
type gatedThemedApp struct{ *themedApp }

func (gatedThemedApp) NeedsPresent() bool     { return false }
func (gatedThemedApp) PresentImmediate() bool { return false }
func (gatedThemedApp) PresentThrottle() bool  { return false }
