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

// themeShare is what the windows of one [Run] share about its theme.
type themeShare struct {
	mgr *toolkit.ThemeManager
	// supplied says mgr is [Config.Theme], which the app may read from any
	// window, with or without a [ThemeSink].
	supplied bool
	// stated is the last mode the system stated to any window, themed or not: what
	// a window reads while the system says nothing. UI thread only, as below.
	stated bool
	// dark and told are what the manager was last told the system says, so that
	// opening a window does not repeat it over what an app's own
	// toolkit.ColorScheme recorded since. lapsed says the system has said nothing
	// after that, so the next mode it states is news even if it is the same one.
	dark, told, lapsed bool
}

// themeFeed carries one window's theme from the manager to its handler. A window
// that is not themed has none, and every method accepts that nil.
type themeFeed struct {
	mgr  *toolkit.ThemeManager
	sink ThemeSink // nil when the app only reads the manager itself
	// repaint asks the window for a frame; nil when it cannot be asked.
	repaint func()
	// surround hands the theme to a window that paints around the handler; nil
	// when it paints nothing there.
	surround    func(*toolkit.Theme)
	unsubscribe func()
	// dirty is raised by the manager, from whatever goroutine changed it.
	dirty atomic.Bool
	// restyled says a theme change has not reached the screen yet, so the next
	// frame presented has to be presented whole.
	restyled bool
	// closed stops a change already being notified from reaching a window that
	// let go in the meantime.
	closed atomic.Bool
}

// newThemedPump is [newAppearancePump] plus the theme. A window is themed when h
// is a [ThemeSink] or the app supplied the manager, which means it reads it
// either way; its system preference then reaches the manager through the same
// pump, and the same reading, that serves an [AppearanceSink].
func newThemedPump(win gw.Backend, h Handler, share *themeShare) *appearancePump {
	sink, _ := h.(ThemeSink)
	if share == nil {
		return newAppearancePump(win, h)
	}
	if sink == nil && !share.supplied {
		p := newAppearancePump(win, h)
		p.stated = &share.stated
		return p
	}
	tee := &themeTee{Handler: h, share: share}
	tee.next, _ = h.(AppearanceSink)
	if src, ok := win.(gw.AppearanceReader); ok && tee.next == nil {
		win = fontless{win, src}
	}
	p := newAppearancePump(win, tee)
	p.stated = &share.stated
	p.share = share
	p.theme = &themeFeed{mgr: share.mgr, sink: sink}
	return p
}

// themeTee tells the manager what the system says, then the handler's own
// [AppearanceSink] if it has one.
type themeTee struct {
	Handler
	share *themeShare
	next  AppearanceSink
}

// tell hands the manager a mode the system states, only when it is not the one
// it was last told, or is stated again after a spell without, so an accent
// change does not overwrite what an app following its own toolkit.ColorScheme
// recorded.
func (s *themeShare) tell(dark bool) {
	if !s.told || s.lapsed || dark != s.dark {
		s.dark, s.told, s.lapsed = dark, true, false
		s.mgr.SetSystemDark(dark)
	}
}

// SystemAppearance tells the manager the stated mode (see tell). An unknown one
// leaves the manager what it had, unless a window without a theme has read
// another one since.
func (t *themeTee) SystemAppearance(a SystemAppearance) {
	s := t.share
	if a.Unknown {
		s.lapsed = true
		// Only a window without a theme can have read a mode the manager
		// was not told.
		if a.Dark != s.dark {
			s.dark = a.Dark
			s.mgr.SetSystemDark(a.Dark)
		}
	} else {
		s.tell(a.Dark)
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

// themedWindowArea is a window that paints around the handler in a theme of its
// own: an Android window, whose margins under the system bars and the keyboard
// are filled with it.
type themedWindowArea interface {
	SetTheme(*toolkit.Theme)
}

// surrounds gives win every theme the handler is given, if it paints with one.
func (f *themeFeed) surrounds(win gw.Backend) {
	if t, ok := win.(themedWindowArea); ok && f != nil {
		f.surround = t.SetTheme
	}
}

// start subscribes to the manager and hands the handler the theme. It follows
// the pump's own start, which told the manager what the system says.
func (f *themeFeed) start() {
	if f == nil {
		return
	}
	f.unsubscribe = f.mgr.OnChange(func() {
		if f.closed.Load() {
			return
		}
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
	if f.dirty.Swap(false) {
		f.restyled = true
		f.use()
	}
}

// wasRestyled reports whether the frame about to be presented follows a theme
// change, and forgets it. It is asked only of a frame that will be presented, so
// one dropped for a short buffer leaves the change owed to the next.
func (f *themeFeed) wasRestyled() bool {
	if f == nil {
		return false
	}
	restyled := f.restyled
	f.restyled = false
	return restyled
}

// close ends the subscription; the manager outlives the window.
func (f *themeFeed) close() {
	if f != nil && f.unsubscribe != nil {
		f.closed.Store(true)
		f.unsubscribe()
	}
}

// use hands the theme in effect to the handler and to the window around it.
func (f *themeFeed) use() {
	theme := f.mgr.Theme()
	if f.sink != nil {
		f.sink.UseTheme(theme)
	}
	if f.surround != nil {
		f.surround(theme)
	}
}
