// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package hpdb

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/albeebe/radiocli/internal/appcontext"
	"github.com/albeebe/radiocli/internal/device"
)

// errMove is what a folder that will not move fails with.
var errMove = errors.New("it would not move")

// The records of a small database, with the fields the parser reads where a real
// one has them.
const (
	testIndex = "TargetModel\tBCDx36HP\r\nDateModified\t03/09/2025 17:00:02\r\n" +
		"StateInfo\tStateId=0\tCountryId=0\t_MultipleStates\t\r\n" +
		"StateInfo\tStateId=54\tCountryId=1\tWest Virginia\tWV\r\n"

	testWide = "Conventional\tAgencyId=1\tStateId=0\tAir Shows\tOff\t\tConventional\r\n" +
		"C-Group\tCGroupId=1\tAgencyId=1\tAerobatics\tOff\t0.000000\t0.000000\t0.0\tRectangles\r\n" +
		"C-Freq\tCFreqId=1\tCGroupId=1\tAir to Air\tOff\t155550000\tAM\t\t15\r\n" +
		"Rectangle\t\t49.000000\t-131.000000\t25.000000\t-66.750000\r\n"

	testState = "Conventional\tCountyId=2\tStateId=54\tPocahontas\tOff\t\tConventional\r\n" +
		"C-Group\tCGroupId=2\tCountyId=2\tSheriff\tOff\t38.400000\t-79.900000\t4.0\tCircle\r\n" +
		"C-Freq\tCFreqId=2\tCGroupId=2\t Dispatch\tOff\t155550000\tFM\tTONE=C136.5\t2\r\n" +
		"C-Freq\tshort\r\n" +
		"C-Freq\tCFreqId=3\tCGroupId=2\tBroken\tOff\tnothing\tFM\t\t2\r\n" +
		"Trunk\tTrunkId=3\tStateId=54\tWV SIRN\tOff\t\tP25Standard\r\n" +
		"Site\tSiteId=4\tTrunkId=3\tMarlinton\tOff\t38.200000\t-80.000000\t20.0\tAUTO\tStandard\tWide\tCircle\t\t\t\t\t\t1A0\tGlobal\r\n" +
		"T-Freq\tTFreqId=0\tSiteId=4\t\t\t769106250\t1\tSrch\r\n" +
		"T-Freq\tTFreqId=0\tSiteId=4\t\t\t769206250\t2\t7\r\n" +
		"T-Group\tTGroupId=5\tTrunkId=3\tAll\tOff\r\n" +
		"Rectangle\t\t1.0\t2.0\t3.0\t4.0\r\n" +
		"TGID\tTid=6\r\n"
)

// write puts a file in place, making its folder.
func write(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

// original makes a database as a card holds one, and returns its folder.
func original(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), folderName)
	write(t, filepath.Join(dir, indexFile), testIndex)
	write(t, filepath.Join(dir, "s_000000.hpd"), testWide)
	write(t, filepath.Join(dir, "s_000054.hpd"), testState)
	write(t, filepath.Join(dir, ".DS_Store"), "junk")
	return dir
}

// imported makes a copy of one, and returns its folder.
func imported(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), importedName)
	if _, err := Import(context.Background(), original(t), dir); err != nil {
		t.Fatalf("importing: %v", err)
	}
	return dir
}

// moving has folders moved by a fake for one test.
func moving(t *testing.T, fake func(from, to string) error) {
	t.Helper()
	t.Cleanup(func() { rename = os.Rename })
	rename = fake
}

// TestDir covers where the copy is kept.
//
// Coverage: 100% (2 test cases covering both paths)
//
// Test cases:
//   - Beside: it is beside the config file
//   - Nowhere: a machine with no place for a config file is reported
func TestDir(t *testing.T) {
	t.Run("Beside", func(t *testing.T) {
		got, err := Dir(&appcontext.Config{Path: filepath.Join("somewhere", "config.json")})
		if err != nil || got != filepath.Join("somewhere", "database") {
			t.Errorf("got %q, %v", got, err)
		}
	})
	t.Run("Nowhere", func(t *testing.T) {
		for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
			t.Setenv(name, "")
		}
		if _, err := Dir(&appcontext.Config{}); err == nil {
			t.Error("a folder was found with nowhere to put it")
		}
	})
}

// TestImport covers copying a database.
//
// Coverage: 100% (6 test cases covering every path)
//
// Test cases:
//   - Copies: the copy opens, says what it holds and has no junk in it
//   - Replaces: an earlier copy is replaced and nothing is left beside it
//   - KeepsOld: an import that fails leaves the earlier copy working
//   - NoParent: a folder that cannot be made is reported
//   - NoRoom: a folder that cannot be written to is reported
//   - CannotReplace: a copy that will not go into place is reported
func TestImport(t *testing.T) {
	ctx := context.Background()

	t.Run("Copies", func(t *testing.T) {
		source, dir := original(t), filepath.Join(t.TempDir(), "new", importedName)
		info, err := Import(ctx, source, dir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Files != 3 || info.Bytes != int64(len(testIndex+testWide+testState)) || info.Published != "2025-03-09" ||
			info.Channels != 3 || info.Systems != 1 || info.Sites != 1 || info.Source != source {
			t.Errorf("got %+v", info)
		}
		d, err := Open(dir)
		if err != nil || !d.Info.Imported.Equal(info.Imported) || d.states["54"] != "West Virginia" {
			t.Errorf("opened %+v, %v", d, err)
		}
		if _, err := os.Stat(filepath.Join(dir, ".DS_Store")); err == nil {
			t.Error("junk was copied")
		}
	})
	t.Run("Replaces", func(t *testing.T) {
		dir := imported(t)
		write(t, filepath.Join(dir, "s_000099.hpd"), "left over")
		if _, err := Import(ctx, original(t), dir); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "s_000099.hpd")); err == nil {
			t.Error("the old copy was merged into")
		}
		if beside, _ := os.ReadDir(filepath.Dir(dir)); len(beside) != 1 {
			t.Errorf("left %v", beside)
		}
	})
	t.Run("KeepsOld", func(t *testing.T) {
		dir, broken := imported(t), original(t)
		if err := os.Remove(filepath.Join(broken, "s_000054.hpd")); err != nil {
			t.Fatal(err)
		}
		if _, err := Import(ctx, broken, dir); err == nil {
			t.Fatal("half a database was imported")
		}
		if _, err := Open(dir); err != nil {
			t.Errorf("the old copy is gone: %v", err)
		}
		if beside, _ := os.ReadDir(filepath.Dir(dir)); len(beside) != 1 {
			t.Errorf("left %v", beside)
		}
	})
	t.Run("NoParent", func(t *testing.T) {
		blocked := filepath.Join(t.TempDir(), "file")
		write(t, blocked, "")
		if _, err := Import(ctx, original(t), filepath.Join(blocked, "in", importedName)); err == nil {
			t.Error("a folder was made inside a file")
		}
	})
	t.Run("NoRoom", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("a read only folder on Windows still takes new files")
		}
		if os.Geteuid() == 0 {
			t.Skip("the superuser is not stopped by file permissions")
		}
		closed := t.TempDir()
		if err := os.Chmod(closed, 0o500); err != nil {
			t.Fatal(err)
		}
		if _, err := Import(ctx, original(t), filepath.Join(closed, importedName)); err == nil {
			t.Error("a copy was made in a folder that cannot be written to")
		}
	})
	t.Run("CannotReplace", func(t *testing.T) {
		moving(t, func(string, string) error { return errMove })
		if _, err := Import(ctx, original(t), filepath.Join(t.TempDir(), importedName)); !errors.Is(err, errMove) {
			t.Errorf("got %v", err)
		}
	})
}

// TestOpen covers opening a copy.
//
// Coverage: 100% (3 test cases covering every path)
//
// Test cases:
//   - None: no copy is told apart, and the way to make one is given
//   - Damaged: a copy whose details cannot be read is reported
//   - NoIndex: a copy missing its list of states is reported
func TestOpen(t *testing.T) {
	t.Run("None", func(t *testing.T) {
		_, err := Open(t.TempDir())
		if !errors.Is(err, ErrNone) || !strings.Contains(err.Error(), "Mass Storage") ||
			!strings.Contains(err.Error(), "radiocli database import") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("Damaged", func(t *testing.T) {
		dir := imported(t)
		write(t, filepath.Join(dir, infoFile), "{")
		if _, err := Open(dir); err == nil || errors.Is(err, ErrNone) {
			t.Errorf("got %v", err)
		}
	})
	t.Run("NoIndex", func(t *testing.T) {
		dir := imported(t)
		if err := os.Remove(filepath.Join(dir, indexFile)); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("got %v", err)
		}
	})
}

// TestSource covers finding the database in a named folder.
//
// Coverage: 100% (2 test cases covering both paths)
//
// Test cases:
//   - Found: a card, its folder, a backup and the database itself are all taken
//   - Missing: a folder without one is refused
func TestSource(t *testing.T) {
	t.Run("Found", func(t *testing.T) {
		root := t.TempDir()
		want := filepath.Join(root, "BCDx36HP", folderName)
		write(t, filepath.Join(want, indexFile), testIndex)
		for _, path := range []string{root, filepath.Dir(want), want} {
			if got, err := Source(path); err != nil || got != want {
				t.Errorf("%s gave %q, %v", path, got, err)
			}
		}
	})
	t.Run("Missing", func(t *testing.T) {
		if _, err := Source(t.TempDir()); err == nil || !strings.Contains(err.Error(), "radiocli backup") {
			t.Errorf("got %v", err)
		}
	})
}

// TestDatabase_Find covers looking frequencies up.
//
// Coverage: 100% (3 test cases covering both paths)
//
// Test cases:
//   - Finds: channels and sites are found with everything they belong to
//   - Rounded: a frequency the scanner rounded is still found
//   - Unreadable: a copy that cannot be read is reported
func TestDatabase_Find(t *testing.T) {
	ctx := context.Background()

	t.Run("Finds", func(t *testing.T) {
		d, err := Open(imported(t))
		if err != nil {
			t.Fatal(err)
		}
		got, err := d.Find(ctx, 155_550_000, 769_106_250, 769_206_250, 100_000_000)
		if err != nil || len(got) != 3 || len(got[155_550_000]) != 2 || len(got[769_106_250]) != 1 {
			t.Fatalf("got %+v, %v", got, err)
		}
		wide, county := got[155_550_000][0], got[155_550_000][1]
		if wide.name != "Air to Air" || wide.service != "Aircraft" || len(wide.area.boxes) != 1 {
			t.Errorf("got %+v", wide)
		}
		want := Entry{
			frequency: 155_550_000, kind: KindChannel, name: "Dispatch", system: "Pocahontas",
			technology: "Conventional", state: "54", department: "Sheriff", service: "Law Dispatch",
			tone: Tone{ctcss, "136.5"}, area: &area{center: Position{38.4, -79.9}, radius: 4},
		}
		if !reflect.DeepEqual(county, want) {
			t.Errorf("got %+v, want %+v", county, want)
		}
		site := got[769_106_250][0]
		if site.kind != KindSite || site.name != "Marlinton" || site.system != "WV SIRN" ||
			site.tone != (Tone{nac, "1A0"}) || len(site.area.boxes) != 0 {
			t.Errorf("got %+v", site)
		}
		if tone := got[769_206_250][0].tone; tone != (Tone{colorCode, "7"}) {
			t.Errorf("a frequency's own code was passed over for %v", tone)
		}
	})
	t.Run("Rounded", func(t *testing.T) {
		d, _ := Open(imported(t))
		if got, err := d.Find(ctx, 769_106_300); err != nil || len(got) != 1 {
			t.Errorf("got %v, %v", got, err)
		}
		if got, err := d.Find(ctx, 769_106_350); err != nil || len(got) != 0 {
			t.Errorf("got %v, %v", got, err)
		}
	})
	t.Run("Unreadable", func(t *testing.T) {
		d := &Database{dir: filepath.Join(t.TempDir(), "gone")}
		if _, err := d.Find(ctx, 155_550_000); err == nil {
			t.Error("a missing folder was read")
		}
	})
}

// Test_copyFile covers copying one file.
//
// Coverage: 100% (2 test cases covering the failures)
//
// Test cases:
//   - NoSource: a file that is not there is reported
//   - NoDestination: a file that cannot be made is reported
func Test_copyFile(t *testing.T) {
	t.Run("NoSource", func(t *testing.T) {
		if _, err := copyFile(filepath.Join(t.TempDir(), "gone"), filepath.Join(t.TempDir(), "to")); err == nil {
			t.Error("a missing file was copied")
		}
	})
	t.Run("NoDestination", func(t *testing.T) {
		from := filepath.Join(t.TempDir(), "from")
		write(t, from, "x")
		if _, err := copyFile(from, filepath.Join(t.TempDir(), "gone", "to")); err == nil {
			t.Error("a file was made in a missing folder")
		}
	})
}

// Test_fill covers copying into an empty folder, and the checks on the copy.
//
// Coverage: 100% (8 test cases covering every failure)
//
// Test cases:
//   - NoSource: a folder that cannot be listed is reported
//   - Cancelled: a cancelled copy stops
//   - CannotCopy: a file that cannot be read is reported
//   - IndexUnreadable: a copy that cannot be read back is reported
//   - Incomplete: a missing state is reported
//   - CheckFails: a copy that cannot be gone through is reported
//   - Empty: a database with no channels is refused
//   - CannotFinish: details that cannot be written are reported
func Test_fill(t *testing.T) {
	ctx := context.Background()

	// fails expects a copy to be refused for a reason.
	fails := func(t *testing.T, ctx context.Context, source, dir, reason string) {
		t.Helper()
		if _, err := fill(ctx, source, dir); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("got %v, want it to say %q", err, reason)
		}
	}

	t.Run("NoSource", func(t *testing.T) {
		fails(t, ctx, filepath.Join(t.TempDir(), "gone"), t.TempDir(), "reading the database")
	})
	t.Run("Cancelled", func(t *testing.T) {
		stopped, cancel := context.WithCancel(ctx)
		cancel()
		fails(t, stopped, original(t), t.TempDir(), "canceled")
	})
	t.Run("CannotCopy", func(t *testing.T) {
		source := original(t)
		if err := os.Mkdir(filepath.Join(source, "s_000055.hpd"), 0o755); err != nil {
			t.Fatal(err)
		}
		fails(t, ctx, source, t.TempDir(), "copying the database")
	})
	t.Run("IndexUnreadable", func(t *testing.T) {
		t.Cleanup(func() { readFile = os.ReadFile })
		readFile = func(string) ([]byte, error) { return nil, fs.ErrPermission }
		fails(t, ctx, original(t), t.TempDir(), "checking the copy")
	})
	t.Run("Incomplete", func(t *testing.T) {
		source := original(t)
		if err := os.Remove(filepath.Join(source, "s_000054.hpd")); err != nil {
			t.Fatal(err)
		}
		fails(t, ctx, source, t.TempDir(), "1 of the 2 states it lists are missing")
	})
	t.Run("CheckFails", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "s_000099.hpd"), 0o755); err != nil {
			t.Fatal(err)
		}
		fails(t, ctx, original(t), dir, "checking the copy")
	})
	t.Run("Empty", func(t *testing.T) {
		source := original(t)
		write(t, filepath.Join(source, "s_000000.hpd"), "")
		write(t, filepath.Join(source, "s_000054.hpd"), "")
		fails(t, ctx, source, t.TempDir(), "lists no channels")
	})
	t.Run("CannotFinish", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, infoFile), 0o755); err != nil {
			t.Fatal(err)
		}
		fails(t, ctx, original(t), dir, "finishing the copy")
	})
}

// Test_read covers going through the files.
//
// Coverage: 100% (1 test case covering the path the others do not)
//
// Test cases:
//   - Cancelled: a cancelled read stops
func Test_read(t *testing.T) {
	t.Run("Cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, _, err := read(ctx, original(t), func(device.Frequency) bool { return true })
		if !errors.Is(err, context.Canceled) {
			t.Errorf("got %v", err)
		}
	})
}

// Test_replace covers putting a copy into place.
//
// Coverage: 100% (2 test cases covering what the import tests do not)
//
// Test cases:
//   - PutsBack: the old copy comes back when the new one will not go in
//   - CannotPutBack: the old copy is kept, and said to be, when it will not
func Test_replace(t *testing.T) {
	t.Run("PutsBack", func(t *testing.T) {
		dir := imported(t)
		staging := dir + "-new"
		moving(t, func(from, to string) error {
			if from == staging {
				return errMove
			}
			return os.Rename(from, to)
		})
		if err := replace(staging, dir); !errors.Is(err, errMove) {
			t.Errorf("got %v", err)
		}
		if _, err := Open(dir); err != nil {
			t.Errorf("the old copy did not come back: %v", err)
		}
	})
	t.Run("CannotPutBack", func(t *testing.T) {
		dir := imported(t)
		staging := dir + "-new"
		moving(t, func(from, to string) error {
			if from != dir {
				return errMove
			}
			return os.Rename(from, to)
		})
		err := replace(staging, dir)
		if !errors.Is(err, errMove) || !strings.Contains(err.Error(), staging+".old") {
			t.Errorf("got %v", err)
		}
		if _, err := Open(staging + ".old"); err != nil {
			t.Errorf("the old copy was lost: %v", err)
		}
	})
}
