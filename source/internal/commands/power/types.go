// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package power

// report is the result "power off" renders.
type report struct {
	// Acknowledged reports whether the scanner answered before it went. False
	// means the command was sent and nothing came back.
	Acknowledged bool `json:"acknowledged"`
}
