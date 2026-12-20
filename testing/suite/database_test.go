// Copyright 2026 Alan Beebe (radiocli.com). All Rights Reserved.
// Author: Alan Beebe
// Created: 12/20/2026

package suite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// databaseReport is the part of the "database" JSON the tests look at.
type databaseReport struct {
	Published string `json:"published"`
	Files     int    `json:"files"`
	Channels  int    `json:"channels"`
	Sites     int    `json:"sites"`
}

// fakeDatabase makes a folder like one "backup" writes, holding a small radio
// database, and returns it.
func fakeDatabase(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "HPDB")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("building the database: %v", err)
	}
	for name, body := range map[string]string{
		"hpdb.cfg": "DateModified\t03/09/2025 17:00:02\r\nStateInfo\tStateId=54\tCountryId=1\tWest Virginia\tWV\r\n",
		"s_000054.hpd": "Conventional\tCountyId=2\tStateId=54\tPocahontas\tOff\t\tConventional\r\n" +
			"C-Group\tCGroupId=2\tCountyId=2\tSheriff\tOff\t38.400000\t-79.900000\t4.0\tCircle\r\n" +
			"C-Freq\tCFreqId=2\tCGroupId=2\tDispatch\tOff\t155550000\tFM\tNAC=237\t2\r\n" +
			"Trunk\tTrunkId=3\tStateId=54\tWV SIRN\tOff\t\tP25Standard\r\n" +
			"Site\tSiteId=4\tTrunkId=3\tMarlinton\tOff\t38.200000\t-80.000000\t20.0\tAUTO\tStandard\tWide\tCircle\t\t\t\t\t\t1A0\tGlobal\r\n" +
			"T-Freq\tTFreqId=0\tSiteId=4\t\t\t769106250\t1\tSrch\r\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatalf("building the database: %v", err)
		}
	}
	return root
}

// TestDatabase checks that what was imported is reported. The copy goes beside
// the suite's own config file, so nobody's real one is touched.
func TestDatabase(t *testing.T) {
	mustRun(t, "database", "import", "--from", fakeDatabase(t))

	var report databaseReport
	mustJSON(t, &report, "database")
	if report != (databaseReport{Published: "2025-03-09", Files: 2, Channels: 1, Sites: 1}) {
		t.Errorf("reported %+v", report)
	}
}

// TestDatabaseImport checks that a bad import is refused and the copy there
// before it still works.
func TestDatabaseImport(t *testing.T) {
	mustRun(t, "database", "import", "--from", fakeDatabase(t))

	broken := fakeDatabase(t)
	if err := os.Remove(filepath.Join(broken, "HPDB", "s_000054.hpd")); err != nil {
		t.Fatal(err)
	}
	// The folder being copied is announced before anything can go wrong with it,
	// so the error is not the first line and mustFail does not fit.
	res := run(t, "database", "import", "--from", broken)
	if res.code != 1 || !strings.Contains(res.stderr, "\nerror: ") || !strings.Contains(res.stderr, "is not whole") {
		t.Errorf("exited %d with %q, wanted it refused as not whole", res.code, res.stderr)
	}
	mustFail(t, "does not hold a scanner's database", "database", "import", "--from", t.TempDir())
	mustRun(t, "database")
}
