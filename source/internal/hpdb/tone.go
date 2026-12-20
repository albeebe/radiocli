// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package hpdb

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseTone reads a tone as a person types it or as the scanner prints it.
//
// Parameters:
//   - text: the tone, such as "136.5", "CTCSS 136.5Hz", "DCS 023" or "NAC 237h"
//
// Returns:
//   - the tone
//   - error if the text is not a tone
func ParseTone(text string) (Tone, error) {
	typed := strings.ToUpper(strings.Join(strings.Fields(text), " "))

	// A bare number has to have a point, because "131" could be either kind.
	if strings.Contains(typed, ".") && typed[0] >= '0' && typed[0] <= '9' {
		typed = "CTCSS " + typed
	}
	for _, spelling := range []struct{ prefix, kind string }{
		{"CTCSS ", ctcss}, {"DCS ", dcs}, {"NAC ", nac}, {"COLOR CODE ", colorCode}, {"RAN ", ran},
	} {
		value, found := strings.CutPrefix(typed, spelling.prefix)
		if !found {
			continue
		}
		switch spelling.kind {
		case ctcss:
			value = strings.TrimSpace(strings.TrimSuffix(value, "HZ"))
		case nac:
			value = strings.TrimSuffix(value, "H")
		}
		if tone, ok := newTone(spelling.kind, value); ok {
			return tone, nil
		}
	}
	return Tone{}, fmt.Errorf("%q is not a tone: want one such as \"136.5\", \"CTCSS 136.5Hz\", "+
		"\"DCS 023\", \"NAC 237h\", \"Color Code 1\" or \"RAN 1\"", text)
}

// String writes a tone the way the scanner does, so that it can be compared by
// eye with what "discover" prints and pasted back in.
//
// Returns:
//   - the tone, such as "CTCSS 136.5Hz", or "" for none
func (t Tone) String() string {
	switch t.kind {
	case "":
		return ""
	case ctcss:
		return t.kind + " " + t.value + "Hz"
	case nac:
		return t.kind + " " + t.value + "h"
	default:
		return t.kind + " " + t.value
	}
}

// compare says how the tone an entry is listed with compares with one that was
// heard.
//
// Parameters:
//   - heard: the tone that was heard, zero when none was decoded
//
// Returns:
//   - ToneSame, ToneUnknown or ToneDifferent
func (t Tone) compare(heard Tone) string {
	switch {
	case t.kind == "" || heard.kind == "":
		return ToneUnknown
	case t == heard:
		return ToneSame
	default:
		return ToneDifferent
	}
}

// newTone puts a tone into its one form.
//
// Parameters:
//   - kind: which kind of tone it is
//   - value: the tone, without its kind or unit
//
// Returns:
//   - the tone
//   - false if the value is not one of that kind
func newTone(kind, value string) (Tone, bool) {
	switch kind {
	case ctcss:
		hertz, err := strconv.ParseFloat(value, 64)
		if err != nil || !(hertz >= 1 && hertz < 1000) {
			return Tone{}, false
		}
		return Tone{kind, strconv.FormatFloat(hertz, 'f', 1, 64)}, true
	case dcs:
		code, err := strconv.ParseUint(value, 8, 9)
		return Tone{kind, fmt.Sprintf("%03o", code)}, err == nil
	case nac:
		code, err := strconv.ParseUint(value, 16, 12)
		return Tone{kind, fmt.Sprintf("%03X", code)}, err == nil
	default:
		code, err := strconv.ParseUint(value, 10, 6)
		return Tone{kind, strconv.FormatUint(code, 10)}, err == nil
	}
}

// storedTone reads a tone as the database writes it.
//
// Parameters:
//   - text: the field, such as "TONE=C136.5", "TONE=D023", "NAC=237",
//     "ColorCode=1", "RAN=1", or the bare color code of a trunked frequency
//
// Returns:
//   - the tone, zero when the field is empty, says to search for one, or holds
//     something that is not a tone
func storedTone(text string) Tone {
	name, value, named := strings.Cut(text, "=")
	if !named {
		name, value = "ColorCode", text
	}

	kind := map[string]string{"NAC": nac, "ColorCode": colorCode, "RAN": ran}[name]
	if name == "TONE" && value != "" {
		kind = map[byte]string{'C': ctcss, 'D': dcs}[value[0]]
		value = value[1:]
	}
	if kind == "" {
		return Tone{}
	}
	// A value that is not a tone leaves the zero one.
	if tone, ok := newTone(kind, value); ok {
		return tone
	}
	return Tone{}
}
