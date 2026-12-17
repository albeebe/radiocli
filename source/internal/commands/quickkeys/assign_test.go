// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"errors"
	"testing"

	"github.com/albeebe/radiocli/internal/device"
)

// Test_open covers opening an entry's menu.
//
// Coverage: 100% (1 test case covering the path the commands do not reach)
//
// Test cases:
//   - WrongList: a list that opened instead of the one wanted is left unchanged
func Test_open(t *testing.T) {
	fast(t)

	// Verify that a look-alike name is caught before anything is chosen.
	t.Run("WrongList", func(t *testing.T) {
		r := newRadio()
		r.title = "GREENDALE VOLUNTEERS"
		app, _, _ := newApp(t, r)
		refuses(t, app, "so nothing was changed", "set", "list", "GREENDALE", "60")
		if r.get("GREENDALE").key != "5" || r.page != "" {
			t.Errorf("left it on %s with the scanner on %q", r.get("GREENDALE").key, r.page)
		}
	})
}

// Test_saved covers waiting for the scanner to take a key.
//
// Coverage: 100% (4 test cases covering what the commands do not reach)
//
// Test cases:
//   - InUse: a list key taken since it was looked up is reported
//   - Asked: a question about sharing that was not expected is not answered
//   - Stuck: a scanner that never finishes is reported
//   - Cancelled: a run that is cancelled while waiting stops
func Test_saved(t *testing.T) {
	fast(t)
	client := func(r *radio) *device.Scanner { return device.New(fakeConn{reply: r.reply}) }

	// Verify the scanner's own refusal.
	t.Run("InUse", func(t *testing.T) {
		if err := saved(context.Background(), client(&radio{page: "in use"}), setListKey, true); err == nil {
			t.Fatal("the refusal was not reported")
		} else {
			has(t, err.Error(), "will not share it")
		}
	})

	// Verify that yes is not pressed.
	t.Run("Asked", func(t *testing.T) {
		r := &radio{page: "shared"}
		if err := saved(context.Background(), client(r), setSystemKey, false); err == nil {
			t.Fatal("the question was not reported")
		} else {
			has(t, err.Error(), "--share")
		}
		if len(r.sent) != 1 {
			t.Errorf("sent %v, want the screen read and nothing pressed", r.sent)
		}
	})

	// Verify the limit on waiting.
	t.Run("Stuck", func(t *testing.T) {
		if err := saved(context.Background(), client(&radio{page: "busy", screen: "Please Wait"}), setSystemKey, false); err == nil {
			t.Fatal("a scanner that never finished was not reported")
		} else {
			has(t, err.Error(), "did not finish")
		}
	})

	// Verify that the wait can be interrupted.
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := saved(ctx, client(&radio{page: "busy", screen: "Please Wait"}), setSystemKey, false)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("reported %v, want the cancellation", err)
		}
	})
}
