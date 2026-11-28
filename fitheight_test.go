// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import (
	"errors"
	"testing"

	gw "github.com/go-widgets/window"
)

type fixedPref struct{ h float64 }

func (f *fixedPref) PreferredHeight(width float64) float64 { return f.h + width/1000 }

func TestFitterResizesOnlyWhenTheTargetChanges(t *testing.T) {
	var calls [][2]int
	p := &fixedPref{h: 200}
	f := &fitter{h: p, set: func(w, h int) error { calls = append(calls, [2]int{w, h}); return nil }}

	f.follow(960, 2) // 480 pt wide: 200.48 -> 201
	f.follow(960, 2)
	if len(calls) != 1 || calls[0] != [2]int{480, 201} {
		t.Fatalf("calls = %v, want one call of 480x201", calls)
	}
	p.h = 240
	f.follow(960, 2)
	f.follow(960, 2)
	if len(calls) != 2 || calls[1] != [2]int{480, 241} {
		t.Fatalf("calls = %v, want a second call of 480x241", calls)
	}
}

// The target is in logical points: the same window measured at 1x and 2x asks
// for the same size.
func TestFitterAsksTheSameSizeAtEveryScale(t *testing.T) {
	var got [][2]int
	for _, scale := range []float64{1, 2} {
		f := &fitter{h: &fixedPref{h: 200}, set: func(w, h int) error { got = append(got, [2]int{w, h}); return nil }}
		f.follow(int(480*scale), scale)
	}
	if len(got) != 2 || got[0] != got[1] {
		t.Fatalf("1x and 2x asked for %v", got)
	}
}

func TestFitterRetriesAWindowThatIsNotThereYetButNotOneThatCannotResize(t *testing.T) {
	n := 0
	var err error = ErrNoWindow
	f := &fitter{h: &fixedPref{h: 100}, set: func(int, int) error { n++; return err }}
	f.follow(100, 1)
	f.follow(100, 1)
	if n != 2 {
		t.Fatalf("a window not open yet was asked %d times, want 2 (retried)", n)
	}
	err = errors.Join(gw.ErrNotSupported)
	f.follow(100, 1)
	f.follow(100, 1)
	if n != 3 {
		t.Fatalf("after ErrNotSupported the window was asked %d times in all, want 3 (once more, then never)", n)
	}
}

func TestMaxHeightIsTheCallersElseTheScreens(t *testing.T) {
	old := visibleScreenHeight
	t.Cleanup(func() { visibleScreenHeight = old })
	visibleScreenHeight = func() (int, bool) { return 900, true }
	if got := maxHeight(500); got != 500 {
		t.Errorf("caller's cap: %v", got)
	}
	if got := maxHeight(0); got != 900 {
		t.Errorf("screen cap: %v", got)
	}
	visibleScreenHeight = func() (int, bool) { return 0, false }
	if got := maxHeight(0); got != 0 {
		t.Errorf("no screen: %v, want no cap", got)
	}
}
