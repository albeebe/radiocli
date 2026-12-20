// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package hpdb

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/albeebe/radiocli/internal/device"
)

// index reads the file that lists the states.
//
// Parameters:
//   - data: the contents of the file
//
// Returns:
//   - the name of each state, by its number
//   - the day the database was published as YYYY-MM-DD, empty when it does not
//     say
func index(data []byte) (map[string]string, string) {
	states, published := map[string]string{}, ""
	for line := range strings.Lines(string(data)) {
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		switch {
		case fields[0] == "StateInfo" && len(fields) > 3:
			name := fields[3]
			if name == "_MultipleStates" {
				name = "Multiple states"
			}
			states[strings.TrimPrefix(fields[1], "StateId=")] = name
		case fields[0] == "DateModified" && len(fields) > 1 && len(fields[1]) >= 10:
			// Month first. Databases come out on Sundays, and 03/09/2025 was one
			// only when it is read as March.
			day := fields[1]
			published = day[6:10] + "-" + day[0:2] + "-" + day[3:5]
		}
	}
	return states, published
}

// number reads a coordinate or a radius.
//
// Parameters:
//   - text: the field
//
// Returns:
//   - its value, zero when it is not a number, which the database also uses for
//     one that is not known
func number(text string) float64 {
	value, _ := strconv.ParseFloat(text, 64)
	return value
}

// file reads every record of one of the database's files.
//
// Parameters:
//   - data: the contents of the file
func (p *parser) file(data []byte) {
	for len(data) > 0 {
		var line []byte
		line, data, _ = bytes.Cut(data, []byte("\n"))
		kind, _, _ := bytes.Cut(line, []byte("\t"))

		// Most records are talkgroups, which are not split up at all.
		least := recordFields[string(kind)]
		if least == 0 {
			continue
		}
		fields := strings.Split(strings.TrimRight(string(line), "\r"), "\t")
		if len(fields) < least {
			continue
		}
		if len(fields) > 3 {
			// The name. Some were entered with a space in front.
			fields[3] = strings.TrimSpace(fields[3])
		}
		p.record(fields)
	}
}

// keep adds an entry for a frequency if it is one that was asked for.
//
// Parameters:
//   - hertz: the frequency as the database writes it
//   - name: what to call the entry
//   - service: the number of its service type, empty for a site
//   - tone: the tone it is listed with
func (p *parser) keep(hertz, name, service string, tone Tone) {
	value, err := strconv.ParseInt(hertz, 10, 64)
	if err != nil || !p.want(device.Frequency(value)) {
		return
	}
	entry := p.parent
	entry.frequency, entry.name, entry.tone = device.Frequency(value), name, tone
	entry.service = serviceTypes[service]
	p.found = append(p.found, entry)
}

// record reads one record.
//
// Parameters:
//   - f: its fields, as many as its kind needs
func (p *parser) record(f []string) {
	switch f[0] {
	case "Conventional", "Trunk":
		p.parent = Entry{system: f[3], technology: f[6], state: strings.TrimPrefix(f[2], "StateId="), area: &area{}}
		if f[0] == "Trunk" {
			p.counts.systems++
		}
	case "C-Group":
		p.parent.kind, p.parent.department = KindChannel, f[3]
		p.parent.area = &area{center: Position{number(f[5]), number(f[6])}, radius: number(f[7])}
	case "Site":
		p.counts.sites++
		p.parent.kind, p.parent.name = KindSite, f[3]
		p.parent.area = &area{center: Position{number(f[5]), number(f[6])}, radius: number(f[7])}
		p.site = storedTone("NAC=" + f[17])
	case "T-Group":
		// The boxes after this are a talkgroup department's, not the last
		// site's.
		p.parent.area = &area{}
	case "Rectangle":
		// Added through the pointer, so that it reaches entries kept already.
		a, b, c, d := number(f[2]), number(f[3]), number(f[4]), number(f[5])
		p.parent.area.boxes = append(p.parent.area.boxes,
			box{south: min(a, c), north: max(a, c), west: min(b, d), east: max(b, d)})
	case "C-Freq":
		p.counts.channels++
		p.keep(f[5], f[3], f[8], storedTone(f[7]))
	case "T-Freq":
		tone := storedTone(f[7])
		if tone.kind == "" {
			tone = p.site
		}
		p.keep(f[5], p.parent.name, "", tone)
	}
}
