// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import (
	"errors"
	"sync/atomic"

	"github.com/go-widgets/toolkit"
	gw "github.com/go-widgets/window"
)

// ThemeSink is an optional [Handler] capability: the handler is handed the theme
// in effect, and follows the system's light/dark preference with no wiring of
// its own.
//
// UseTheme is called before the first frame and again after each change: the
// system switching while the app follows it, or [toolkit.ThemeManager.SetMode]
// (or SetFamily) on [Config.Theme]. It is always called on the UI thread, from
// the loop and never from the goroutine that called SetMode, so the handler may
// touch its scene directly. It may arrive before the first Resize.
//
// The handler keeps its widgets and only draws them with the new theme, so
// selection, scroll, focus and text being edited are untouched. The frame that
// follows is presented whole, whatever DamageRects reports.
//
// The manager is [Config.Theme], or a default-family one following the system
// when that is nil. It applies to [Run] and [OpenWindow]; a host using [Bind]
// themes its handler itself.
type ThemeSink interface {
	UseTheme(*toolkit.Theme)
}

// defaultThemeManager is the manager of an app that supplied none: the toolkit's
// default family, following the system.
func defaultThemeManager() *toolkit.ThemeManager {
	family, _ := toolkit.ThemeFamilyNamed("default")
	return toolkit.NewThemeManager(family)
}

// themeFeed carries one window's theme from the manager to its handler. A window
// that is not themed has none, and every method accepts that nil.
type themeFeed struct {
	mgr  *toolkit.ThemeManager
	sink ThemeSink // nil when the app only reads the manager itself
	// repaint asks the window for a frame; nil when it cannot be asked.
	repaint     func()
	unsubscribe func()
	// dirty is raised by the manager, from whatever goroutine changed it.
	dirty atomic.Bool
	// restyled says the frame being composed follows a theme change, so all of it
	// has to be presented.
	restyled bool
}

// newThemedPump is [newAppearancePump] plus the theme. A window is themed when h
// is a [ThemeSink] or the app supplied mgr, which means it reads it either way;
// its system preference then reaches mgr through the same pump, and the same
// reading, that serves an [AppearanceSink].
func newThemedPump(win gw.Backend, h Handler, mgr *toolkit.ThemeManager, supplied bool) *appearancePump {
	sink, _ := h.(ThemeSink)
	if mgr == nil || (sink == nil && !supplied) {
		return newAppearancePump(win, h)
	}
	tee := &themeTee{Handler: h, mgr: mgr}
	tee.next, _ = h.(AppearanceSink)
	if src, ok := win.(gw.AppearanceReader); ok && tee.next == nil {
		win = fontless{win, src}
	}
	p := newAppearancePump(win, tee)
	p.theme = &themeFeed{mgr: mgr, sink: sink}
	return p
}

// themeTee tells the manager what the system says, then the handler's own
// [AppearanceSink] if it has one.
type themeTee struct {
	Handler
	mgr        *toolkit.ThemeManager
	next       AppearanceSink
	dark, told bool
}

// SystemAppearance tells the manager only when the preference itself moved, so
// an accent change does not overwrite what an app following its own
// toolkit.ColorScheme recorded.
func (t *themeTee) SystemAppearance(a SystemAppearance) {
	if !t.told || a.Dark != t.dark {
		t.dark, t.told = a.Dark, true
		t.mgr.SetSystemDark(a.Dark)
	}
	if t.next != nil {
		t.next.SystemAppearance(a)
	}
}

// fontless is a window whose system font nobody will read: it is around 8 MB.
type fontless struct {
	gw.Backend
	reader gw.AppearanceReader
}

func (f fontless) Appearance() gw.Appearance { return f.reader.Appearance() }

func (f fontless) SystemFontTTF() ([]byte, error) { return nil, errors.ErrUnsupported }

// attach says how to ask the window for a frame.
func (f *themeFeed) attach(repaint func()) {
	if f != nil {
		f.repaint = repaint
	}
}

// start subscribes to the manager and hands the handler the theme. It follows
// the pump's own start, which told the manager what the system says.
func (f *themeFeed) start() {
	if f == nil {
		return
	}
	f.unsubscribe = f.mgr.OnChange(func() {
		f.dirty.Store(true)
		if f.repaint != nil {
			f.repaint()
		}
	})
	// Lowered before the theme is read, so a change racing it is not lost.
	f.dirty.Store(false)
	f.use()
}

// poll hands over a changed theme. It is called at the top of every frame.
func (f *themeFeed) poll() {
	if f == nil {
		return
	}
	f.restyled = f.dirty.Swap(false)
	if f.restyled {
		f.use()
	}
}

// wasRestyled reports whether the frame being composed follows a theme change.
func (f *themeFeed) wasRestyled() bool { return f != nil && f.restyled }

// close ends the subscription; the manager outlives the window.
func (f *themeFeed) close() {
	if f != nil && f.unsubscribe != nil {
		f.unsubscribe()
	}
}

// use hands the handler the theme in effect.
func (f *themeFeed) use() {
	if f.sink != nil {
		f.sink.UseTheme(f.mgr.Theme())
	}
}
