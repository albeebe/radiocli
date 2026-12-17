// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/16/2026

package quickkeys

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/albeebe/radiocli/internal/device"
	"github.com/albeebe/radiocli/internal/menus"
	"github.com/albeebe/radiocli/internal/navigate"
)

// assign puts an entry on a key, or takes it off the one it has.
//
// The protocol has no command for this, so it is done in the entry's own menu. The
// menus are left again whatever happens, because a scanner parked in one refuses
// nearly everything else.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to change
//   - n: the entry to change
//   - key: the key to put it on, or noKey for none
//   - share: whether to accept the scanner's question about sharing a key
//
// Returns:
//   - error if the menus cannot be walked, if the scanner will not take the key, or
//     if it cannot be taken out of the menus
func assign(ctx context.Context, client *device.Scanner, n *node, key int, share bool) error {
	err := choose(ctx, client, n, key, share)
	if _, left := menus.Leave(ctx, client); err == nil {
		err = left
	}
	return err
}

// choose walks to the list an entry's key is chosen from, and chooses one.
//
// It is chosen by its position rather than by turning the knob to it, because the
// list has a hundred and one rows. The first is for no key, so a key is one further
// down than its number.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to change
//   - n: the entry to change
//   - key: the key to put it on, or noKey for none
//   - share: whether to accept the scanner's question about sharing a key
//
// Returns:
//   - error if the menus cannot be walked, or if the scanner will not take the key
func choose(ctx context.Context, client *device.Scanner, n *node, key int, share bool) error {
	if err := open(ctx, client, n); err != nil {
		return err
	}

	row := map[string]string{
		kindList:       setListKey,
		kindSystem:     setSystemKey,
		kindDepartment: setDepartmentKey,
		kindSite:       setSiteKey,
	}[n.kind]
	if n.kind == kindSystem {
		if err := menus.Select(ctx, client, editSystemOption); err != nil {
			return fmt.Errorf("looking for %q: %w", editSystemOption, err)
		}
	}
	if err := menus.Select(ctx, client, row); err != nil {
		return fmt.Errorf("looking for %q: %w", row, err)
	}
	if err := menus.Settle(ctx, client); err != nil {
		return err
	}
	if err := client.SetMenuValue(ctx, strconv.Itoa(key+1)); err != nil {
		return fmt.Errorf("choosing the quick key: %w", err)
	}
	return saved(ctx, client, row, share)
}

// open puts the scanner on the menu of one entry.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to walk
//   - n: the entry to open
//
// Returns:
//   - error if the menu cannot be opened, or is not the one for the entry
func open(ctx context.Context, client *device.Scanner, n *node) error {
	if n.kind != kindList {
		id := map[string]device.MenuID{
			kindSystem:     device.MenuSystem,
			kindDepartment: device.MenuDepartment,
			kindSite:       device.MenuSite,
		}[n.kind]
		if err := client.OpenMenu(ctx, id, n.index); err != nil {
			return fmt.Errorf("opening the menu of %s: %w", n.label(), err)
		}
		return nil
	}

	if _, err := navigate.ToFavoritesList(ctx, client, n.index); err != nil {
		return err
	}
	if err := menus.Settle(ctx, client); err != nil {
		return err
	}

	// Lists are found by the name on the screen, which the scanner cuts short. Two
	// lists that start the same way look alike there, so the menu is checked
	// against the whole name before anything is changed in it.
	info, err := client.MenuInfo(ctx)
	if err != nil {
		return fmt.Errorf("checking which list was opened: %w", err)
	}
	if !strings.EqualFold(strings.TrimSpace(info.Title), strings.TrimSpace(n.name)) {
		return fmt.Errorf("the scanner opened %q instead of %q, so nothing was changed: "+
			"the two names look the same on its screen, and renaming one of them fixes it", info.Title, n.name)
	}
	return nil
}

// saved waits for the scanner to take the key that was chosen, answering what it
// asks on the way.
//
// Parameters:
//   - ctx: context for cancellation and timeouts
//   - client: the scanner to watch
//   - row: the menu entry the scanner goes back to once it is done
//   - share: whether to accept the question about sharing a key
//
// Returns:
//   - error if the scanner refuses the key, if it asks about sharing one that was
//     not to be shared, or if it does not finish
func saved(ctx context.Context, client *device.Scanner, row string, share bool) error {
	answered := false
	for poll := 0; poll < savePolls; poll++ {
		d, err := client.Display(ctx)
		if err != nil {
			return fmt.Errorf("reading the screen after choosing the quick key: %w", err)
		}
		var screen strings.Builder
		for _, l := range d.Lines {
			screen.WriteString(l.Text + "\n")
		}

		switch {
		case strings.Contains(screen.String(), promptKeyInUse):
			return errors.New("the scanner says that quick key is in use and will not share it: " +
				"run \"radiocli quick-keys\" to find a free one")
		case strings.Contains(screen.String(), promptKeyIsShared):
			if !share {
				return errors.New("the scanner says something else has that quick key: pass --share to put both on it")
			}
			if !answered {
				if err := menus.Confirm(ctx, client); err != nil {
					return err
				}
				answered = true
			}
		default:
			if on, err := menus.HighlightedRow(ctx, client); err == nil && strings.EqualFold(on.Text, row) {
				return nil
			}
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(saveGap):
		}
	}
	return errors.New("the scanner did not finish saving the quick key: " +
		"run \"radiocli quick-keys\" to see whether it changed")
}
