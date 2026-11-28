// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import "testing"

// This file sorts first on purpose: the guard it holds is also leaned on by every
// window that does not fit its height (bind passes a nil fitter), and without the
// guard those tests crash the whole test binary before this assertion can speak.
func TestFitterIgnoresWhatItCannotMeasure(t *testing.T) {
	called := false
	set := func(int, int) error { called = true; return nil }
	follow := func(name string, f *fitter, widthPx int, scale float64) {
		t.Helper()
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s: follow must return quietly, it raised %v", name, r)
			}
		}()
		f.follow(widthPx, scale)
	}
	follow("no fitter", nil, 100, 1)
	follow("no setter", &fitter{h: &fixedPref{h: 100}}, 100, 1)
	follow("no scale", &fitter{h: &fixedPref{h: 100}, set: set}, 100, 0)
	follow("no width", &fitter{h: &fixedPref{h: 100}, set: set}, 0, 1)
	follow("no opinion", &fitter{h: &fixedPref{h: -5}, set: set}, 100, 1)
	if called {
		t.Fatal("the window was resized without a measurement")
	}
}
