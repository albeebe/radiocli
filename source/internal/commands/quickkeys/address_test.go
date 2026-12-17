// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"slices"
	"testing"
)

// Test_address covers the parts an address is taken apart into and built from.
//
// Coverage: 100% (3 test cases covering every method and compare)
//
// Test cases:
//   - Parts: each depth of address gives its group, key and depth
//   - Under: an address is under the ones that lead to it and no others
//   - Order: addresses sort by number and not by spelling
func Test_address(t *testing.T) {
	// Verify what each depth of address is made of.
	t.Run("Parts", func(t *testing.T) {
		for _, c := range []struct {
			a     address
			group address
			key   int
			depth int
		}{{"5", "", 5, 1}, {"5.10", "5", 10, 2}, {"5.10.0", "5.10", 0, 3}} {
			if c.a.group() != c.group || c.a.key() != c.key || c.a.depth() != c.depth {
				t.Errorf("%s is key %d under %q at depth %d, want %+v", c.a, c.a.key(), c.a.group(), c.a.depth(), c)
			}
			if got := c.a.group().with(c.key); got != c.a {
				t.Errorf("putting %s back together gave %s", c.a, got)
			}
		}
		if address("").depth() != 0 {
			t.Error("the empty address has a depth")
		}
	})

	// Verify that 5 is not taken to be above 57.
	t.Run("Under", func(t *testing.T) {
		for _, c := range []struct {
			a, above address
			want     bool
		}{{"5.1", "5", true}, {"5.1.2", "5", true}, {"5", "5", false}, {"57.1", "5", false}, {"5", "", true}, {"", "", false}} {
			if got := c.a.under(c.above); got != c.want {
				t.Errorf("%q under %q is %v, want %v", c.a, c.above, got, c.want)
			}
		}
	})

	// Verify the order, level by level.
	t.Run("Order", func(t *testing.T) {
		got := []address{"10", "9.1", "9", "9.10", "9.2", "9.1.3"}
		slices.SortFunc(got, compare)
		if want := []address{"9", "9.1", "9.1.3", "9.2", "9.10", "10"}; !slices.Equal(got, want) {
			t.Errorf("sorted to %v, want %v", got, want)
		}
	})
}

// Test_parseAddress covers reading an address off the command line.
//
// Coverage: 100% (3 test cases covering parseAddress and parseAddresses)
//
// Test cases:
//   - Good: every depth is read, and leading zeros are dropped
//   - Bad: anything else is refused
//   - Several: each address is kept once, and one bad one refuses them all
func Test_parseAddress(t *testing.T) {
	// Verify what is accepted.
	t.Run("Good", func(t *testing.T) {
		for typed, want := range map[string]address{"5": "5", "0.99": "0.99", "05.1.02": "5.1.2"} {
			if got, err := parseAddress(typed); err != nil || got != want {
				t.Errorf("%q gave %q and %v, want %q", typed, got, err, want)
			}
		}
	})

	// Verify what is not.
	t.Run("Bad", func(t *testing.T) {
		for _, typed := range []string{"", "100", "-1", "5.", ".5", "5.x", "1.2.3.4", "5 1"} {
			if got, err := parseAddress(typed); err == nil {
				t.Errorf("%q was read as %q, want it refused", typed, got)
			}
		}
	})

	// Verify a list of them.
	t.Run("Several", func(t *testing.T) {
		if got, err := parseAddresses([]string{"5", "6.1", "05"}); err != nil || !slices.Equal(got, []address{"5", "6.1"}) {
			t.Errorf("got %v and %v, want 5 and 6.1", got, err)
		}
		if _, err := parseAddresses([]string{"5", "five"}); err == nil {
			t.Error("a bad address among good ones was accepted")
		}
	})
}
