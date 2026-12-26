// Copyright (c) 2026 the go-widgets authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package application

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	_ "unsafe" // for go:linkname

	"github.com/go-widgets/android"
	"github.com/go-widgets/toolkit"
	gw "github.com/go-widgets/window"
)

// openAndroidHost is what window's Open calls inside an APK. It is built on
// every Linux, so the real Android back-end can be run here without an Android;
// Open itself only takes that path under GOOS=android. The signature is not
// checked by the compiler and has to match window's.
// A signature change in window would go unnoticed by the linkname.
//
//go:linkname openAndroidHost github.com/go-widgets/window.openAndroidHost
func openAndroidHost(gw.Config) (gw.Backend, error)

// hostScheme stands in for the Java host: it announces a scheme, a surface and
// a status bar over its top rows, then every scheme sent on the returned
// channel. The function reads the surface's pixels, from the memfd the back-end
// hands the host, or nothing before it has.
func hostScheme(t *testing.T, first android.ColorScheme) (chan<- android.ColorScheme, func() []byte) {
	t.Helper()
	name := fmt.Sprintf("gw-application-test-%d-%s", os.Getpid(), t.Name())
	ln, err := net.Listen("unix", "@"+name)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(android.EnvSocket, name)
	later := make(chan android.ColorScheme)
	surface := filepath.Join(t.TempDir(), "surface.rgba")
	done := make(chan struct{})
	var shared atomic.Pointer[os.File]
	t.Cleanup(func() {
		close(done)
		ln.Close()
		if f := shared.Load(); f != nil {
			f.Close()
		}
	})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		go receiveSurface(conn.(*net.UnixConn), &shared)
		send := func(typ uint8, body []byte) { _ = android.WriteMessage(conn, typ, body) }
		send(android.MsgColorScheme, []byte{byte(first)})
		send(android.MsgConfig, android.EncodeConfig(android.Config{W: 8, H: 8, Density: 100, BufPath: surface}))
		send(android.MsgInsets, android.EncodeInsets(android.Insets{Top: 2}))
		for {
			select {
			case s := <-later:
				send(android.MsgColorScheme, []byte{byte(s)})
			case <-done:
				return
			}
		}
	}()
	return later, func() []byte {
		px := make([]byte, 8*8*4)
		f := shared.Load()
		if f == nil {
			return nil
		}
		if _, err := f.ReadAt(px, 0); err != nil {
			return nil
		}
		return px
	}
}

// receiveSurface drains what the back-end sends, keeping the descriptor that
// comes with its framebuffer.
func receiveSurface(conn *net.UnixConn, shared *atomic.Pointer[os.File]) {
	buf, oob := make([]byte, 4096), make([]byte, 128)
	for {
		n, oobn, _, _, err := conn.ReadMsgUnix(buf, oob)
		if err != nil || n == 0 {
			return
		}
		messages, _ := syscall.ParseSocketControlMessage(oob[:oobn])
		for _, m := range messages {
			fds, _ := syscall.ParseUnixRights(&m)
			for _, fd := range fds {
				if old := shared.Swap(os.NewFile(uintptr(fd), "surface")); old != nil {
					old.Close()
				}
			}
		}
	}
}

// hostThemed reports, for each theme it is handed, whether it is the dark one.
type hostThemed struct {
	plainHandler
	dark chan bool
}

func (h *hostThemed) UseTheme(th *toolkit.Theme) {
	family, _ := toolkit.ThemeFamilyNamed("default")
	h.dark <- th.Background == family.Dark().Background
}

// TestRunFollowsTheAndroidHostTheme runs the Android back-end window hands out
// against a fake host: the system's mode reaches UseTheme at start and on each
// switch, with the handler wired to nothing else.
func TestRunFollowsTheAndroidHostTheme(t *testing.T) {
	for _, start := range []struct {
		first, then android.ColorScheme
		dark        bool
	}{
		{android.ColorSchemeDark, android.ColorSchemeLight, true},
		{android.ColorSchemeLight, android.ColorSchemeDark, false},
	} {
		t.Run(fmt.Sprintf("dark=%v", start.dark), func(t *testing.T) {
			host, _ := hostScheme(t, start.first)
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

			app := &hostThemed{dark: make(chan bool, 16)}
			ran := make(chan error, 1)
			go func() { ran <- run(Config{Title: "t"}, app, nil, nil) }()
			themed := func(want bool) {
				t.Helper()
				select {
				case got := <-app.dark:
					if got != want {
						t.Fatalf("handed a theme with dark=%v, want %v", got, want)
					}
				case err := <-ran:
					t.Fatalf("run returned early: %v", err)
				case <-time.After(10 * time.Second):
					t.Fatalf("no theme with dark=%v", want)
				}
			}
			themed(start.dark)
			host <- start.then
			themed(!start.dark)
			host <- start.first
			themed(start.dark)

			(<-opened).Close()
			select {
			case <-ran:
			case <-time.After(10 * time.Second):
				t.Fatal("run did not return after Close")
			}
		})
	}
}
