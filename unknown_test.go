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
