// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package suite

import "testing"

// TestPowerOff checks that turning the scanner off has to be confirmed.
//
// It stops there. A scanner that has been turned off stays off until somebody
// presses its button, so confirming it would end the run and every run after it.
func TestPowerOff(t *testing.T) {
	t.Run("power off without yes", func(t *testing.T) {
		mustFail(t, "pass --yes", "power", "off")
	})
}
