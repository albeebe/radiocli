// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 8/27/2026

//go:build cgo && (darwin || windows)

package audioout

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/ebitengine/oto/v3"
)

// fakeOtoPlayer stands in for oto's player, which cannot be made without a
// sound card.
type fakeOtoPlayer struct {
	closeErr error // What Close answers with
	closes   int   // How many times Close was called
	plays    int   // How many times Play was called
	buffer   int   // What SetBufferSize was last given
	atPlay   int   // What buffer was when Play was called
}

// Close counts the teardown rather than doing one.
func (f *fakeOtoPlayer) Close() error { f.closes++; return f.closeErr }

// Play counts the start rather than doing one.
func (f *fakeOtoPlayer) Play() { f.plays++; f.atPlay = f.buffer }

// SetBufferSize keeps what it was given.
func (f *fakeOtoPlayer) SetBufferSize(bytes int) { f.buffer = bytes }

// useStartOto points openOto at a fake for the length of one test.
//
// Parameters:
//   - t: the test to restore the real one at the end of
//   - fn: what openOto should reach the hardware through instead
func useStartOto(t *testing.T, fn func(time.Duration, io.Reader) (otoPlayer, error)) {
	t.Helper()
	was := startOto
	startOto = fn
	t.Cleanup(func() { startOto = was })
}

// useOtoContext points startOtoDevice at a fake library for the length of one
// test, as though this process had not opened the audio yet.
//
// Parameters:
//   - t: the test to restore the real one at the end of
//   - fn: what opens the audio instead
func useOtoContext(t *testing.T, fn func(*oto.NewContextOptions) (*oto.Context, chan struct{}, error)) {
	t.Helper()
	wasContext, wasPlayer := newOtoContext, newOtoPlayer
	forget := func() { otoContextOnce, otoContext, otoContextErr = sync.Once{}, nil, nil }
	forget()
	newOtoContext = fn
	t.Cleanup(func() {
		newOtoContext, newOtoPlayer = wasContext, wasPlayer
		forget()
	})
}

// TestOtoPlaybackClose tests the otoPlayback.Close method with 100% coverage.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - AlreadyGivenBack: closing a playback holding no player does nothing
//   - LivePlayer: the player is closed and a second Close is harmless
func TestOtoPlaybackClose(t *testing.T) {
	// Verify that closing a playback whose player is already gone is quiet and
	// safe, which is what makes a second Close harmless.
	t.Run("AlreadyGivenBack", func(t *testing.T) {
		p := &otoPlayback{}
		p.Close()

		if p.player != nil {
			t.Error("Close left a player behind on a playback that had none")
		}
	})

	// Verify that a live player is closed exactly once however many times Close
	// is called, since the commands close on the way out of more than one path.
	t.Run("LivePlayer", func(t *testing.T) {
		// An error from Close is deliberately ignored rather than reported, so
		// a failing one has to be as harmless as a working one.
		f := &fakeOtoPlayer{closeErr: errors.New("the device had already gone")}
		p := &otoPlayback{player: f}

		p.Close()
		p.Close()

		if f.closes != 1 {
			t.Errorf("the player was closed %d times, want once", f.closes)
		}
		if p.player != nil {
			t.Error("Close left the player behind")
		}
	})
}

// Test_fillReaderRead tests the fillReader.Read method with 100% coverage.
//
// Coverage: 100% (1 test case covering all branches)
//
// Test cases:
//   - FillsAndNeverEnds: the whole buffer is filled and the stream never ends
func Test_fillReaderRead(t *testing.T) {
	// Verify that the buffer comes back filled and that nothing about the
	// return says the audio has finished, since a short read would stop the
	// player for good.
	t.Run("FillsAndNeverEnds", func(t *testing.T) {
		r := fillReader{fill: func(out []byte) {
			for i := range out {
				out[i] = 7
			}
		}}

		buf := make([]byte, 8)
		n, err := r.Read(buf)

		if err != nil {
			t.Errorf("Read gave %v, want nil so the player keeps going", err)
		}
		if n != len(buf) {
			t.Errorf("Read filled %d of %d bytes; a short read ends the stream", n, len(buf))
		}
		if !bytes.Equal(buf, bytes.Repeat([]byte{7}, 8)) {
			t.Errorf("Read gave %v, want the whole buffer filled", buf)
		}
	})
}

// Test_openOto tests the openOto function with 100% coverage.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - ReportsAFailureToOpen: the library's own failure is passed on
//   - StartsPlaying: the player is started, reads from the ring, and asks both
//     the device and the player for the cushion openOto worked out
func Test_openOto(t *testing.T) {
	// Verify that a machine with no audio at all reports it rather than
	// returning a playback that will never play.
	t.Run("ReportsAFailureToOpen", func(t *testing.T) {
		failed := errors.New("no audio device")
		useStartOto(t, func(time.Duration, io.Reader) (otoPlayer, error) {
			return nil, failed
		})

		out, err := openOto(20, func([]byte) {})

		if !errors.Is(err, failed) {
			t.Errorf("got %v, want the library's own failure passed on", err)
		}
		if out != nil {
			t.Error("openOto gave a playback as well as an error")
		}
	})

	// Verify that the player is started, that it reads from the ring, and that
	// the device is asked to stand behind the same amount the other backend
	// asks for, which is what makes the two comparable.
	t.Run("StartsPlaying", func(t *testing.T) {
		f := &fakeOtoPlayer{}
		var gotBuffer time.Duration
		var gotReader io.Reader

		useStartOto(t, func(buffer time.Duration, r io.Reader) (otoPlayer, error) {
			gotBuffer, gotReader = buffer, r
			return f, nil
		})

		filled := false
		out, err := openOto(20, func([]byte) { filled = true })

		if err != nil {
			t.Fatalf("openOto failed: %v", err)
		}
		if f.plays != 1 {
			t.Errorf("the player was started %d times, want once", f.plays)
		}
		if want := 20 * otoPeriods * time.Millisecond; gotBuffer != want {
			t.Errorf("the device was asked to hold %s, want %s", gotBuffer, want)
		}

		// The library's own default is half a second, which the ring cannot fill
		// and which plays everything that much later.
		if want := otoPeriods * FrameBytes; f.atPlay != want {
			t.Errorf("the player read %d bytes at a time when it started, want %d", f.atPlay, want)
		}

		// The reader has to reach the fill function, or the speakers play
		// whatever was already in the buffer forever.
		if _, err := gotReader.Read(make([]byte, 4)); err != nil {
			t.Fatalf("reading from the player's source failed: %v", err)
		}
		if !filled {
			t.Error("the player's source did not reach the ring")
		}

		out.Close()
		if f.closes != 1 {
			t.Errorf("the player was closed %d times, want once", f.closes)
		}
	})
}

// Test_startOtoDevice tests the startOtoDevice function with 100% coverage.
//
// Coverage: 100% (2 test cases covering all branches)
//
// Test cases:
//   - OpensOnce: the audio is opened once, waited for, and shared by every player
//   - KeepsTheFailure: a failure to open it is given to every later caller too
func Test_startOtoDevice(t *testing.T) {
	// Verify what the library is asked for, that nothing plays before it is
	// ready, and that a second player does not open the audio again, which the
	// library refuses.
	t.Run("OpensOnce", func(t *testing.T) {
		context, made := &oto.Context{}, &oto.Player{}
		ready := make(chan struct{})
		opened, isReady := 0, false
		var asked oto.NewContextOptions
		useOtoContext(t, func(options *oto.NewContextOptions) (*oto.Context, chan struct{}, error) {
			opened++
			asked = *options
			go func() {
				time.Sleep(10 * time.Millisecond)
				isReady = true
				close(ready)
			}()
			return context, ready, nil
		})

		var readers []io.Reader
		newOtoPlayer = func(c *oto.Context, r io.Reader) *oto.Player {
			if c != context || !isReady {
				t.Errorf("the player was made on %p with the audio ready: %v", c, isReady)
			}
			readers = append(readers, r)
			return made
		}

		first, second := &bytes.Buffer{}, &bytes.Buffer{}
		for _, r := range []io.Reader{first, second} {
			p, err := startOtoDevice(20*time.Millisecond, r)
			if err != nil {
				t.Fatalf("startOtoDevice failed: %v", err)
			}
			if p != otoPlayer(made) {
				t.Errorf("got %v, want the player the library made", p)
			}
		}

		if opened != 1 {
			t.Errorf("the audio was opened %d times, want once", opened)
		}
		want := oto.NewContextOptions{
			SampleRate: SampleRate, ChannelCount: Channels,
			Format: oto.FormatSignedInt16LE, BufferSize: 20 * time.Millisecond,
		}
		if asked != want {
			t.Errorf("asked the library for %+v, want %+v", asked, want)
		}
		if len(readers) != 2 || readers[0] != first || readers[1] != second {
			t.Error("a player was not given its own source")
		}
	})

	// Verify that the second caller hears why, since the library is only asked
	// the once.
	t.Run("KeepsTheFailure", func(t *testing.T) {
		failed := errors.New("no audio device")
		opened := 0
		useOtoContext(t, func(*oto.NewContextOptions) (*oto.Context, chan struct{}, error) {
			opened++
			return nil, nil, failed
		})

		for range 2 {
			if p, err := startOtoDevice(20*time.Millisecond, &bytes.Buffer{}); !errors.Is(err, failed) || p != nil {
				t.Errorf("got %v and %v, want no player and the library's own failure", p, err)
			}
		}
		if opened != 1 {
			t.Errorf("the audio was opened %d times, want once", opened)
		}
	})
}
