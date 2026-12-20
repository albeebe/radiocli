// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package hpdb

import "testing"

// TestParseTone covers reading a tone as it is typed or printed.
//
// Coverage: 100% (2 test cases covering every path)
//
// Test cases:
//   - Reads: every spelling comes to the one form, which reads back
//   - Refused: what is not a tone is refused
func TestParseTone(t *testing.T) {
	t.Run("Reads", func(t *testing.T) {
		for typed, want := range map[string]string{
			"136.5": "CTCSS 136.5Hz", "136.5 Hz": "CTCSS 136.5Hz", "CTCSS 136.5Hz": "CTCSS 136.5Hz",
			"CTCSS  67.0Hz": "CTCSS 67.0Hz", "ctcss 100": "CTCSS 100.0Hz",
			"DCS 023": "DCS 023", "dcs 23": "DCS 023",
			"NAC 237h": "NAC 237h", "nac 5": "NAC 005h", "NAC 8a1": "NAC 8A1h",
			"Color Code 1": "Color Code 1", "RAN 01": "RAN 1",
		} {
			got, err := ParseTone(typed)
			if err != nil || got.String() != want {
				t.Errorf("%q gave %q, %v", typed, got, err)
			}
			if again, err := ParseTone(got.String()); err != nil || again != got {
				t.Errorf("%q read back as %v, %v", got, again, err)
			}
		}
	})
	t.Run("Refused", func(t *testing.T) {
		for _, typed := range []string{"", ".", "131", "CTCSS x", "CTCSS NaN", "CTCSS 0", "DCS 999", "NAC 12345", "RAN 64", "None"} {
			if got, err := ParseTone(typed); err == nil {
				t.Errorf("%q was read as %v", typed, got)
			}
		}
	})
}

// TestTone_String covers the one tone that has nothing to write.
//
// Coverage: 100% (1 test case covering the path TestParseTone does not)
//
// Test cases:
//   - None: no tone is empty
func TestTone_String(t *testing.T) {
	t.Run("None", func(t *testing.T) {
		if got := (Tone{}).String(); got != "" {
			t.Errorf("got %q", got)
		}
	})
}

// Test_storedTone covers the database's own spellings.
//
// Coverage: 100% (1 test case covering every path)
//
// Test cases:
//   - Reads: each comes to the form the scanner prints, or to none
func Test_storedTone(t *testing.T) {
	t.Run("Reads", func(t *testing.T) {
		for stored, want := range map[string]string{
			"TONE=C136.5": "CTCSS 136.5Hz", "TONE=C100": "CTCSS 100.0Hz", "TONE=D023": "DCS 023",
			"NAC=237": "NAC 237h", "NAC=5": "NAC 005h", "ColorCode=1": "Color Code 1", "RAN=1": "RAN 1", "14": "Color Code 14",
			"": "", "TONE=": "", "TONE=X1": "", "NAC=Srch": "", "Srch": "", "Area=1": "",
		} {
			if got := storedTone(stored).String(); got != want {
				t.Errorf("%q gave %q, want %q", stored, got, want)
			}
		}
	})
}
