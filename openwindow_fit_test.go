// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import (
	"sync"
	"testing"

	"github.com/go-widgets/toolkit"
	gw "github.com/go-widgets/window"
)

// sizedChild is a child that can resize its content and records the requests.
type sizedChild struct {
	*fakeChild
	mu    sync.Mutex
	sizes [][2]int
}

func (c *sizedChild) SetContentSize(w, h int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sizes = append(c.sizes, [2]int{w, h})
	return nil
}

// drawsWhileOpening is a main window whose second window draws its first frame
// before OpenChild has returned, as a real back-end does.
type drawsWhileOpening struct {
	*childParent
	child *sizedChild
	early func()
}

func (p *drawsWhileOpening) OpenChild(cfg gw.Config, root toolkit.Widget, onClose func()) (gw.Child, error) {
	p.child = &sizedChild{fakeChild: &fakeChild{onClose: onClose}}
	p.root = root
	surf := root.(*toolkit.Surface)
	surf.SetBounds(toolkit.Rect{W: 960, H: 300})
	p.early()    // the content grows before the first frame
	surf.Frame() // the window is not there yet
	return p.child, nil
}

// A fit that is asked while the window is still being opened is retried once it
// exists, and then reaches the window; it neither panics nor is forgotten.
func TestAFitAskedBeforeTheWindowExistsReachesItOnTheNextFrame(t *testing.T) {
	p := &drawsWhileOpening{childParent: &childParent{fakeWindow: newFakeWindow(true), scaled: false}}
	withCurrent(t, p)
	cfg := WindowConfig{Width: 480, Height: 300, FitHeight: true, MinHeight: 120, MaxHeight: 900}
	var w *Window
	h := &fitHandler{pref: 200}
	p.early = func() { h.pref = 260 }
	w, err := OpenWindow(cfg, h)
	if err != nil || w == nil {
		t.Fatalf("OpenWindow = %v, %v", w, err)
	}
	if n := len(p.child.sizes); n != 0 {
		t.Fatalf("a window that did not exist yet was resized %d times", n)
	}
	p.root.(*toolkit.Surface).Frame()
	if len(p.child.sizes) != 1 || p.child.sizes[0][1] != 261 {
		t.Fatalf("sizes = %v, want one request for a height of 261", p.child.sizes)
	}
	w.Close()
}

// fitHandler is a handler whose content height is whatever pref says.
type fitHandler struct {
	plainHandler
	pref float64
}

func (f *fitHandler) PreferredHeight(width float64) float64 { return f.pref + width/1000 }
