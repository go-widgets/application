// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import (
	"testing"

	"github.com/go-widgets/toolkit"
	gw "github.com/go-widgets/window"
)

var (
	light   = gw.Appearance{}
	dark    = gw.Appearance{Dark: true}
	unknown = gw.Appearance{Unknown: true}
)

func (w *themedWindow) set(a gw.Appearance) { w.mu.Lock(); w.ap = a; w.mu.Unlock() }

// bothSinks is themed and also takes the raw appearance.
type bothSinks struct {
	*themedApp
	seen []SystemAppearance
}

func (a *bothSinks) SystemAppearance(s SystemAppearance) { a.seen = append(a.seen, s) }

func (a *bothSinks) last(t *testing.T, sent int, wantDark, wantUnknown bool) {
	t.Helper()
	if len(a.seen) != sent {
		t.Fatalf("AppearanceSink was told %d times, want %d", len(a.seen), sent)
	}
	if s := a.seen[sent-1]; s.Dark != wantDark || s.Unknown != wantUnknown {
		t.Fatalf("AppearanceSink: dark=%v unknown=%v, want %v %v", s.Dark, s.Unknown, wantDark, wantUnknown)
	}
}

// runFrom runs app in a window first reporting start.
func runFrom(t *testing.T, start gw.Appearance, cfg Config, h Handler, script func(*themedWindow, func())) {
	t.Helper()
	var w *themedWindow
	w = newThemedWindow(false, func(s *toolkit.Surface) { script(w, func() { frame(s) }) })
	w.ap = start
	withWindow(t, w, false)
	if err := run(cfg, h, nil, nil); err != nil {
		t.Fatal(err)
	}
}

// Unknown at start is not light: a preference the app recorded before Run stands,
// and a dark stated later is followed.
func TestUnknownAtStartThenDark(t *testing.T) {
	mgr := defaultThemeManager()
	mgr.Follow(fixedScheme(true))
	defer mgr.Close()
	app := &bothSinks{themedApp: newThemedApp()}
	runFrom(t, unknown, Config{Theme: mgr}, app, func(w *themedWindow, frame func()) {
		if !mgr.Dark() || !app.dark() {
			t.Fatal("an unknown appearance was read as light")
		}
		app.last(t, 1, false, true)
		w.set(dark)
		frame()
		app.last(t, 2, true, false)
		w.set(light)
		frame()
		app.last(t, 3, false, false)
		if app.dark() {
			t.Fatal("a stated light was not followed")
		}
	})
}

// With no preference ever stated the theme's default stays, and a stated light
// is told even though Dark did not move.
func TestUnknownAtStartThenLight(t *testing.T) {
	app := &bothSinks{themedApp: newThemedApp()}
	runFrom(t, unknown, Config{}, app, func(w *themedWindow, frame func()) {
		if app.themes != 1 || app.dark() {
			t.Fatalf("themes=%d dark=%v, want the default theme", app.themes, app.dark())
		}
		w.set(light)
		frame()
		app.last(t, 2, false, false)
	})
}

// Known then Unknown keeps the known mode, and says that it is now unknown.
func TestKnownThenUnknown(t *testing.T) {
	app := &bothSinks{themedApp: newThemedApp()}
	runFrom(t, dark, Config{}, app, func(w *themedWindow, frame func()) {
		w.set(unknown)
		frame()
		app.last(t, 2, true, true)
		if !app.dark() {
			t.Fatal("unknown after dark turned the theme light")
		}
		frame()
		app.last(t, 2, true, true) // nothing moved since
		w.set(dark)
		frame()
		app.last(t, 3, true, false)
	})
}

// A window opened while the system says nothing is handed the last stated mode.
func TestSecondWindowOpenedWhileUnknown(t *testing.T) {
	mgr := defaultThemeManager()
	runThemed(t, mgr, true, func(parent *themedParent) {
		parent.ap = unknown
		app := &bothSinks{themedApp: newThemedApp()}
		w, err := OpenWindow(WindowConfig{}, app)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		app.last(t, 1, true, true)
		if !mgr.Dark() || !app.dark() {
			t.Fatal("opening a window while unknown turned the theme light")
		}
	})
}

// A mode stated again after a spell without saying is told again, over what the
// app followed in between.
func TestStatedAgainAfterUnknown(t *testing.T) {
	mgr := defaultThemeManager()
	defer mgr.Close()
	app := &bothSinks{themedApp: newThemedApp()}
	runFrom(t, dark, Config{Theme: mgr}, app, func(w *themedWindow, frame func()) {
		w.set(unknown)
		frame()
		mgr.Follow(fixedScheme(false))
		frame()
		if mgr.Dark() {
			t.Fatal("the app's own choice was not kept while unknown")
		}
		w.set(dark)
		frame()
		app.last(t, 3, true, false)
		if !mgr.Dark() || !app.dark() {
			t.Fatal("a dark stated again was not followed")
		}
	})
}

// With no choice of the app's in between, the theme does not move at all.
func TestStatedAgainAfterUnknownDoesNotRestyle(t *testing.T) {
	app := &bothSinks{themedApp: newThemedApp()}
	runFrom(t, dark, Config{}, app, func(w *themedWindow, frame func()) {
		for _, a := range []gw.Appearance{unknown, dark} {
			w.set(a)
			frame()
		}
		if app.themes != 1 || !app.dark() {
			t.Fatalf("themes=%d dark=%v, want the one dark theme", app.themes, app.dark())
		}
	})
}

// rawSink takes the appearance and is not themed.
type rawSink struct {
	plainHandler
	seen []SystemAppearance
}

func (a *rawSink) SystemAppearance(s SystemAppearance) { a.seen = append(a.seen, s) }

// Without any theme, an AppearanceSink keeps the last stated mode too.
func TestUnthemedKnownThenUnknown(t *testing.T) {
	app := &rawSink{}
	runFrom(t, dark, Config{}, app, func(w *themedWindow, frame func()) {
		w.set(unknown)
		frame()
		if len(app.seen) != 2 || !app.seen[1].Dark || !app.seen[1].Unknown {
			t.Fatalf("seen %+v, want the last one dark and unknown", app.seen)
		}
	})
}

// runParent runs main, dark at start, in a window that can open others.
func runParent(t *testing.T, main Handler, script func(*themedParent)) {
	t.Helper()
	parent := &themedParent{childParent: childParent{fakeWindow: newFakeWindow(true)}, script: script}
	parent.ap = dark
	withWindow(t, parent, false)
	if err := run(Config{}, main, nil, nil); err != nil {
		t.Fatal(err)
	}
}

// The last stated mode belongs to the Run: a window that is not themed, opened
// from a themed one with no Config.Theme, is handed it too.
func TestUnthemedSecondWindowOpenedWhileUnknown(t *testing.T) {
	runParent(t, newThemedApp(), func(parent *themedParent) {
		parent.ap = unknown
		app := &rawSink{}
		w, err := OpenWindow(WindowConfig{}, app)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		if len(app.seen) != 1 || !app.seen[0].Dark || !app.seen[0].Unknown {
			t.Fatalf("seen %+v, want dark and unknown", app.seen)
		}
	})
}

// And the other way round: what only an unthemed window read reaches the theme
// of one opened later.
func TestThemedSecondWindowAfterAnUnthemedMain(t *testing.T) {
	runParent(t, &rawSink{}, func(parent *themedParent) {
		parent.ap = unknown
		app := newThemedApp()
		w, err := OpenWindow(WindowConfig{}, app)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		if !app.dark() {
			t.Fatal("the last stated dark was read as light")
		}
	})
}

// openThemed opens a themed window and returns its handler.
func openThemed(t *testing.T) (*themedApp, *Window) {
	t.Helper()
	app := newThemedApp()
	w, err := OpenWindow(WindowConfig{}, app)
	if err != nil {
		t.Fatal(err)
	}
	return app, w
}

// What an unthemed window read after the manager was last told reaches the next
// themed window, whichever way the system moved.
func TestThemedWindowAfterAnUnthemedReadingMoved(t *testing.T) {
	for name, c := range map[string]struct{ told, moved gw.Appearance }{
		"dark to light": {dark, light},
		"light to dark": {light, dark},
	} {
		t.Run(name, func(t *testing.T) {
			runParent(t, &rawSink{}, func(parent *themedParent) {
				parent.ap = c.told
				_, w := openThemed(t)
				w.Close()
				for _, a := range []gw.Appearance{c.moved, unknown} {
					parent.ap = a
					frame(parent.main)
				}
				app, w := openThemed(t)
				defer w.Close()
				if app.dark() != c.moved.Dark {
					t.Fatalf("dark=%v, want the last stated %v", app.dark(), c.moved.Dark)
				}
			})
		})
	}
}

// One spell without saying is news once: after the mode is stated again, an
// accent change does not overwrite what the app followed.
func TestLapseEndsWhenTheModeIsStatedAgain(t *testing.T) {
	mgr := defaultThemeManager()
	defer mgr.Close()
	app := &bothSinks{themedApp: newThemedApp()}
	runFrom(t, dark, Config{Theme: mgr}, app, func(w *themedWindow, frame func()) {
		w.set(unknown)
		frame()
		w.set(dark)
		frame()
		mgr.Follow(fixedScheme(false))
		w.set(gw.Appearance{Dark: true, HasAccent: true})
		frame()
		app.last(t, 4, true, false)
		if mgr.Dark() || app.dark() {
			t.Fatal("an accent change overwrote the app's choice")
		}
	})
}

// wentAndCameBack runs a main window that reads light, does not paint while the
// system goes dark and a second window sees it, then reads light again.
func wentAndCameBack(t *testing.T, then func(mgr *toolkit.ThemeManager, parent *themedParent)) {
	t.Helper()
	mgr := defaultThemeManager()
	defer mgr.Close()
	runThemed(t, mgr, false, func(parent *themedParent) {
		parent.ap = dark
		_, w := openThemed(t)
		w.Close()
		if !mgr.Dark() {
			t.Fatal("the second window did not tell the manager dark")
		}
		parent.ap = light
		frame(parent.main)
		then(mgr, parent)
	})
}

// The reading the main window last had is not what the manager was last told.
func TestAReadingUnchangedForOneWindowStillReachesTheManager(t *testing.T) {
	wentAndCameBack(t, func(mgr *toolkit.ThemeManager, _ *themedParent) {
		if mgr.Dark() {
			t.Fatal("the manager stayed dark with the system back to light")
		}
	})
}

// And a spell without saying does not then overwrite what the app followed.
func TestAFollowAfterAnotherWindowsReadingSurvivesALapse(t *testing.T) {
	wentAndCameBack(t, func(mgr *toolkit.ThemeManager, parent *themedParent) {
		mgr.Follow(fixedScheme(true))
		frame(parent.main)
		if !mgr.Dark() {
			t.Fatal("an unchanged reading overwrote the app's choice")
		}
		parent.ap = unknown
		frame(parent.main)
		if !mgr.Dark() {
			t.Fatal("a system that stopped saying overwrote the app's choice")
		}
	})
}

// What an unthemed window read, once handed to the manager, is what the next
// such reading is compared with.
func TestThemedWindowAfterTheUnthemedReadingMovedTwice(t *testing.T) {
	runParent(t, &rawSink{}, func(parent *themedParent) {
		parent.ap = light
		_, w := openThemed(t)
		w.Close()
		for _, moved := range []gw.Appearance{dark, light} {
			for _, a := range []gw.Appearance{moved, unknown} {
				parent.ap = a
				frame(parent.main)
			}
			app, w := openThemed(t)
			if app.dark() != moved.Dark {
				t.Fatalf("dark=%v, want the last stated %v", app.dark(), moved.Dark)
			}
			w.Close()
		}
	})
}

// A spell only one window has read in full still counts for it, though its own
// reading has not moved since the spell before.
func TestALapseAfterOneAnotherWindowEndedIsNotMissed(t *testing.T) {
	mgr := defaultThemeManager()
	defer mgr.Close()
	runThemed(t, mgr, true, func(parent *themedParent) {
		parent.ap = unknown
		frame(parent.main)
		parent.ap = dark
		_, w := openThemed(t)
		w.Close()
		mgr.Follow(fixedScheme(false))
		parent.ap = unknown
		frame(parent.main)
		frame(parent.main)
		if mgr.Dark() {
			t.Fatal("a system that does not say overwrote the app's choice")
		}
		parent.ap = dark
		frame(parent.main)
		if !mgr.Dark() {
			t.Fatal("dark stated again after a spell did not replace the choice")
		}
	})
}

// A window that only opens during a spell, and never polls, counts it too.
func TestALapseOnlyAWindowsFirstReadingSaw(t *testing.T) {
	mgr := defaultThemeManager()
	defer mgr.Close()
	runThemed(t, mgr, true, func(parent *themedParent) {
		parent.ap = unknown
		_, w := openThemed(t)
		w.Close()
		mgr.Follow(fixedScheme(false))
		parent.ap = dark
		frame(parent.main)
		if !mgr.Dark() {
			t.Fatal("dark stated again after a spell did not replace the choice")
		}
	})
}

// The first mode the system states replaces what the app set before Run, light
// included.
func TestTheFirstStatedLightReplacesADarkSetBeforeRun(t *testing.T) {
	mgr := defaultThemeManager()
	defer mgr.Close()
	mgr.SetSystemDark(true)
	runThemed(t, mgr, false, func(*themedParent) {
		if mgr.Dark() {
			t.Fatal("the stated light did not reach the manager")
		}
	})
}
