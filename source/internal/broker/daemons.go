// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package broker

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"
)

// windowsRefused is the number Windows gives when nothing is listening on a
// socket, WSAECONNREFUSED. Go's syscall.ECONNREFUSED is a different number there,
// so comparing with that alone takes an abandoned socket for a failed search. No
// other system uses a number this high.
const windowsRefused = syscall.Errno(10061)

// Daemons reports every daemon running for the account behind this process,
// whichever scanners they hold.
//
// It connects to each only for as long as the greeting takes and runs nothing,
// so it disturbs no command a daemon is in the middle of. It speaks to a daemon
// of any protocol version, unlike Dial, because the caller wants to hear about
// the old ones most of all.
//
// Returns:
//   - the daemons that answered, which is worth having alongside an error
//   - error if the sockets could not be listed, or something is listening on
//     one that did not greet this as a daemon would, so the list may be short
func Daemons() ([]Daemon, error) {
	paths, err := listSockets()
	if err != nil {
		return nil, err
	}

	var found []Daemon
	var failures []error
	for _, path := range paths {
		d, err := greeting(path)
		switch {
		case err == nil:
			found = append(found, d)
		case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, windowsRefused), errors.Is(err, os.ErrNotExist):
			// Left behind by a daemon that was killed, or removed by one that
			// stopped since the directory was read. Neither is running.
		default:
			failures = append(failures, err)
		}
	}
	return found, errors.Join(failures...)
}

// greeting connects to a daemon, hears who it is, and hangs up.
//
// The whole exchange has a deadline. A daemon that has seized up still accepts
// connections, because the operating system does that for it, and would
// otherwise hold up a caller that only wanted to know its version.
//
// Parameters:
//   - path: the socket to connect to
//
// Returns:
//   - what the daemon said about itself
//   - error if nothing answered, or what did was not a daemon
func greeting(path string) (Daemon, error) {
	network, err := net.DialTimeout("unix", path, dialTimeout)
	if err != nil {
		return Daemon{}, err
	}
	defer network.Close()

	// This only fails on a connection already closed, which the read reports.
	_ = network.SetReadDeadline(time.Now().Add(greetingTimeout))

	c := &Client{net: network, in: bufio.NewScanner(network)}
	c.in.Buffer(make([]byte, 0, 4096), maxRequest)

	hello, err := c.read()
	if err != nil {
		return Daemon{}, fmt.Errorf("waiting for %s to introduce itself: %w", path, err)
	}
	if hello.Type != TypeHello {
		return Daemon{}, fmt.Errorf("%s opened with %q rather than introducing itself", path, hello.Type)
	}
	return Daemon{Port: hello.Port, Version: hello.Version}, nil
}
