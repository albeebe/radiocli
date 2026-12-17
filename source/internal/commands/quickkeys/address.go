// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// compare orders two addresses by number, level by level, so that a key comes
// before the keys under it and 9 comes before 10.
//
// Parameters:
//   - a: the first address
//   - b: the second address
//
// Returns:
//   - a negative number when a comes first, a positive one when b does, and zero
//     when they are the same
func compare(a, b address) int {
	return slices.CompareFunc(a.numbers(), b.numbers(), cmp.Compare[int])
}

// depth is how many numbers an address has.
//
// Returns:
//   - 0 for the empty address, 1 for a list, 2 for a system, and 3 for a
//     department or a site
func (a address) depth() int { return len(a.numbers()) }

// group returns the address a key is under.
//
// Returns:
//   - the address without its last number, which is empty for a list's
func (a address) group() address {
	at := strings.LastIndex(string(a), ".")
	if at < 0 {
		return ""
	}
	return a[:at]
}

// key returns the last number of an address, which is the key itself.
//
// Returns:
//   - the key
func (a address) key() int {
	at := a.numbers()
	return at[len(at)-1]
}

// numbers splits an address into its keys.
//
// Returns:
//   - the keys, outermost first, and none for the empty address
func (a address) numbers() []int {
	if a == "" {
		return nil
	}
	var out []int
	for _, part := range strings.Split(string(a), ".") {
		// Every address is built from numbers, by parseAddress or by with.
		n, _ := strconv.Atoi(part)
		out = append(out, n)
	}
	return out
}

// parseAddress reads an address as it was typed.
//
// Parameters:
//   - typed: what was typed, such as "5.1"
//
// Returns:
//   - the address, with any leading zeros dropped
//   - error if it is not one to three numbers from 0 to 99 with dots between them
func parseAddress(typed string) (address, error) {
	parts := strings.Split(typed, ".")
	var a address
	for _, part := range parts {
		key, err := parseKey(part)
		if err != nil || len(parts) > levels {
			return "", fmt.Errorf("%q is not a quick key: want numbers from 0 to 99, such as 5 for a list, "+
				"5.1 for a system in it, or 5.1.2 for a department or site in that", typed)
		}
		a = a.with(key)
	}
	return a, nil
}

// parseAddresses reads every address on a command line.
//
// Parameters:
//   - typed: what was typed
//
// Returns:
//   - the addresses, each of them once
//   - error if any of them is not an address
func parseAddresses(typed []string) ([]address, error) {
	var out []address
	for _, t := range typed {
		a, err := parseAddress(t)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out, nil
}

// under reports whether an address is somewhere below another.
//
// Parameters:
//   - above: the address it may be below
//
// Returns:
//   - true when it is, and false for the address itself
func (a address) under(above address) bool {
	return above == "" && a != "" || strings.HasPrefix(string(a), string(above)+".")
}

// with adds a key to the end of an address.
//
// Parameters:
//   - key: the key to add
//
// Returns:
//   - the longer address
func (a address) with(key int) address {
	if a == "" {
		return address(strconv.Itoa(key))
	}
	return a + address("."+strconv.Itoa(key))
}
