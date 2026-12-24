// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import "testing"

// This file sorts first on purpose, like aa_fitguard_test.go: every unthemed
// window leans on these guards, and without them those tests crash the whole
// test binary before this assertion can speak.
func TestUnthemedFeedIsInert(t *testing.T) {
	var f *themeFeed
	for name, step := range map[string]func(){
		"attach": func() { f.attach(func() {}) },
		"start":  f.start,
		"poll":   f.poll,
		"close":  f.close,
		"takeRestyled": func() {
			if f.takeRestyled() {
				t.Error("no feed restyled a frame")
			}
		},
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on no feed: %v", name, r)
				}
			}()
			step()
		}()
	}
}

// Nobody to theme (outside Run, or a handler that neither implements
// ThemeSink nor was given Config.Theme) means no feed at all.
func TestNobodyToThemeGetsNoFeed(t *testing.T) {
	for name, share := range map[string]*themeShare{
		"outside Run": nil,
		"no interest": {},
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: %v", name, r)
				}
			}()
			if newThemedPump(nil, nil, share).theme != nil {
				t.Errorf("%s: a feed was built", name)
			}
		}()
	}
}
