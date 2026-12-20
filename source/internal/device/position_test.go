// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package device

import (
	"strings"
	"testing"
)

// TestParsePosition tests the ParsePosition function with 100% coverage.
//
// Coverage: 100% (5 test cases covering all branches)
//
// Test cases:
//   - Valid: a latitude and a longitude separated by a comma are read
//   - Spaces: spaces around either half are forgiven
//   - NoComma: one number on its own is refused
//   - BadLatitude: a latitude that is not a number, or out of range, is refused
//   - BadLongitude: a longitude that is not a number, or out of range, is refused
func TestParsePosition(t *testing.T) {
	// Verify that a pair as this command prints it is read back
	t.Run("Valid", func(t *testing.T) {
		lat, long, err := ParsePosition("38.433056,-79.839722")
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if lat != 38.433056 || long != -79.839722 {
			t.Errorf("got %v, %v, wanted the pair that was given", lat, long)
		}
	})

	// Verify that spaces around either half are forgiven
	t.Run("Spaces", func(t *testing.T) {
		lat, long, err := ParsePosition("  38.4 , -79.8 ")
		if err != nil {
			t.Fatalf("expected no error, got: %v", err)
		}
		if lat != 38.4 || long != -79.8 {
			t.Errorf("got %v, %v, wanted the pair that was given", lat, long)
		}
	})

	// Verify that one number on its own is not a position
	t.Run("NoComma", func(t *testing.T) {
		_, _, err := ParsePosition("38.4")
		if err == nil {
			t.Fatal("expected an error for a single number, got none")
		}
		if !strings.Contains(err.Error(), "is not a position") {
			t.Errorf("expected the message to say it is not a position, got: %v", err)
		}
	})

	// Verify that a latitude that is not degrees on the globe is refused
	t.Run("BadLatitude", func(t *testing.T) {
		if _, _, err := ParsePosition("north,-79.8"); err == nil {
			t.Error("expected an error for a latitude that is not a number, got none")
		}
		if _, _, err := ParsePosition("91,-79.8"); err == nil {
			t.Error("expected an error for a latitude past the pole, got none")
		}
		if _, _, err := ParsePosition("-91,-79.8"); err == nil {
			t.Error("expected an error for a latitude past the pole, got none")
		}
	})

	// Verify that a longitude that is not degrees on the globe is refused
	t.Run("BadLongitude", func(t *testing.T) {
		if _, _, err := ParsePosition("38.4,west"); err == nil {
			t.Error("expected an error for a longitude that is not a number, got none")
		}
		if _, _, err := ParsePosition("38.4,181"); err == nil {
			t.Error("expected an error for a longitude past the meridian, got none")
		}
		if _, _, err := ParsePosition("38.4,-181"); err == nil {
			t.Error("expected an error for a longitude past the meridian, got none")
		}
	})
}
