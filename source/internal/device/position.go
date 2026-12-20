// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package device

import (
	"fmt"
	"strconv"
	"strings"
)

// ParsePosition reads a latitude and longitude written as one argument.
//
// One argument rather than two, because a position is one thing: the pair is
// what a map accepts and what "location" prints, so it can be pasted straight
// back in.
//
// Parameters:
//   - value: a latitude and a longitude separated by a comma
//
// Returns:
//   - the latitude, in degrees from -90 to 90
//   - the longitude, in degrees from -180 to 180
//   - error if value is not a comma separated pair of degrees in range
func ParsePosition(value string) (float64, float64, error) {
	latitude, longitude, found := strings.Cut(value, ",")
	if !found {
		return 0, 0, fmt.Errorf("%q is not a position: want a latitude and a longitude "+
			"separated by a comma, such as 38.433056,-79.839722", value)
	}

	lat, err := strconv.ParseFloat(strings.TrimSpace(latitude), 64)
	if err != nil || lat < -90 || lat > 90 {
		return 0, 0, fmt.Errorf("%q is not a latitude: want degrees from -90 to 90",
			strings.TrimSpace(latitude))
	}

	long, err := strconv.ParseFloat(strings.TrimSpace(longitude), 64)
	if err != nil || long < -180 || long > 180 {
		return 0, 0, fmt.Errorf("%q is not a longitude: want degrees from -180 to 180",
			strings.TrimSpace(longitude))
	}

	return lat, long, nil
}
