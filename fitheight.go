// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import (
	"errors"

	gw "github.com/go-widgets/window"
)

// HeightFitter is an optional [Handler] capability: report the height the
// content needs at a given width, so a secondary window opened with
// [WindowConfig.FitHeight] is exactly that tall and has no empty band under its
// last control. Apple's guidance is "choose an initial window size that
// minimizes empty areas within it".
//
// Both numbers are logical points -- the unit of [WindowConfig] -- so the answer
// does not depend on the display's density, and a window looks the same on a 1x
// and a 2x panel. The window asks again whenever it is drawn, so a handler whose
// content changes height (a message appears, a page is swapped) is followed; it
// must therefore be cheap and must not change the handler's state.
type HeightFitter interface {
	PreferredHeight(width float64) float64
}

// fitter follows a HeightFitter for one window: it re-measures on every frame
// and resizes only when the target changes.
type fitter struct {
	h      HeightFitter
	lo, hi float64
	set    func(w, h int) error // gw.SetContentSize on the window, once it exists
	last   int
}

// maxHeight is the upper bound for a window: the caller's, else the usable
// screen height.
func maxHeight(cfgMax float64) float64 {
	if cfgMax > 0 {
		return cfgMax
	}
	if h, ok := visibleScreenHeight(); ok && h > 0 {
		return float64(h)
	}
	return 0
}

// follow measures at the window's current logical width and resizes when the
// wanted height differs from the last one asked for. widthPx is the surface's
// width in device pixels.
func (f *fitter) follow(widthPx int, scale float64) {
	if f == nil || f.set == nil || scale <= 0 || widthPx <= 0 {
		return
	}
	w := gw.LogicalWidth(widthPx, scale)
	h := gw.FitHeight(f.h.PreferredHeight(w), f.lo, f.hi)
	if h == 0 || h == f.last {
		return
	}
	// A back-end that cannot resize is asked once, not every frame; a window not
	// there yet (its first frame is drawn while it is being opened) is asked again.
	if err := f.set(gw.WholePoints(w), h); err == nil || errors.Is(err, gw.ErrNotSupported) {
		f.last = h
	}
}
