// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import (
	"testing"
	"time"

	"github.com/go-widgets/android"
	"github.com/go-widgets/toolkit"
	gw "github.com/go-widgets/window"
)

// runOnHost runs h on the Android back-end against host, until the test ends.
func runOnHost(t *testing.T, cfg Config, h Handler) gw.Backend {
	t.Helper()
	opened := make(chan gw.Backend, 1)
	origOpen := openWindow
	t.Cleanup(func() { openWindow = origOpen })
	openWindow = func(c gw.Config) (gw.Backend, error) {
		b, err := openAndroidHost(c)
		if err == nil {
			opened <- b
		}
		return b, err
	}
	ran := make(chan error, 1)
	go func() { ran <- run(cfg, h, nil, nil) }()
	select {
	case b := <-opened:
		t.Cleanup(func() {
			b.Close()
			select {
			case <-ran:
			case <-time.After(10 * time.Second):
				t.Error("run did not return after Close")
			}
		})
		return b
	case err := <-ran:
		t.Fatalf("run returned early: %v", err)
		return nil
	}
}

// wantMargin waits for the surface's first pixel, under the status bar, to be
// the default family's background in that mode.
func wantMargin(t *testing.T, surface func() []byte, dark bool, when string) {
	t.Helper()
	family, _ := toolkit.ThemeFamilyNamed("default")
	bg := family.Light().Background
	if dark {
		bg = family.Dark().Background
	}
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		px := surface()
		if len(px) >= 4 && px[0] == bg.R && px[1] == bg.G && px[2] == bg.B {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("%s: the margin is %v, want %v", when, px[:min(len(px), 4)], bg)
		}
	}
}

// The margin follows the system at start and on each switch.
func TestAndroidMarginsFollowTheSystem(t *testing.T) {
	for name, c := range map[string]struct {
		first, then android.ColorScheme
		dark        bool
	}{
		"light": {android.ColorSchemeLight, android.ColorSchemeDark, false},
		"dark":  {android.ColorSchemeDark, android.ColorSchemeLight, true},
	} {
		t.Run(name, func(t *testing.T) {
			host, surface := hostScheme(t, c.first)
			runOnHost(t, Config{}, &hostThemed{dark: make(chan bool, 16)})
			wantMargin(t, surface, c.dark, "at start")
			host <- c.then
			wantMargin(t, surface, !c.dark, "after a switch")
			host <- c.first
			wantMargin(t, surface, c.dark, "after switching back")
		})
	}
}

// A forced mode wins over the system, with a manager the app supplied and no
// ThemeSink.
func TestAndroidMarginsFollowTheForcedMode(t *testing.T) {
	host, surface := hostScheme(t, android.ColorSchemeDark)
	themes := defaultThemeManager()
	themes.SetMode(toolkit.ThemeLight)
	b := runOnHost(t, Config{Theme: themes}, &plainHandler{})
	wantMargin(t, surface, false, "forced light on a dark system")

	system := b.(gw.AppearanceReader)
	for _, s := range []android.ColorScheme{android.ColorSchemeLight, android.ColorSchemeDark} {
		host <- s
		for end := time.Now().Add(10 * time.Second); system.Appearance().Dark != (s == android.ColorSchemeDark); time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("scheme %d was not read", s)
			}
		}
		time.Sleep(100 * time.Millisecond) // several frames
		wantMargin(t, surface, false, "forced light through a system switch")
	}

	themes.SetMode(toolkit.ThemeDark)
	wantMargin(t, surface, true, "forced dark, live")
	themes.SetMode(toolkit.ThemeLight)
	wantMargin(t, surface, false, "forced light again")
	themes.SetMode(toolkit.ThemeSystem)
	wantMargin(t, surface, true, "back to the dark system")
}
