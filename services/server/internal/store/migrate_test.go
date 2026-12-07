package store

import (
	"strings"
	"testing"
	"testing/fstest"
)

func file(body string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(body)} }

func TestLoadMigrationsOrdersByVersion(t *testing.T) {
	got, err := LoadMigrations(fstest.MapFS{
		"0002_second.sql": file("SELECT 2;"),
		"0001_first.sql":  file("SELECT 1;"),
		"0003_third.sql":  file("SELECT 3;"),
	})
	if err != nil {
		t.Fatalf("LoadMigrations: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d migrations, want 3", len(got))
	}
	for i, want := range []string{"first", "second", "third"} {
		if got[i].Version != i+1 || got[i].Name != want {
			t.Errorf("migration %d = %04d_%s, want %04d_%s", i, got[i].Version, got[i].Name, i+1, want)
		}
	}
	if got[1].SQL != "SELECT 2;" {
		t.Errorf("SQL = %q", got[1].SQL)
	}
}

func TestLoadMigrationsRejectsBadInput(t *testing.T) {
	cases := map[string]struct {
		fsys fstest.MapFS
		want string
	}{
		"gap":             {fstest.MapFS{"0001_a.sql": file("x"), "0003_c.sql": file("x")}, "without gaps"},
		"not from one":    {fstest.MapFS{"0002_a.sql": file("x")}, "without gaps"},
		"duplicate":       {fstest.MapFS{"0001_a.sql": file("x"), "0001_b.sql": file("x")}, "duplicates"},
		"bad name":        {fstest.MapFS{"1_init.sql": file("x")}, "NNNN_name.sql"},
		"uppercase name":  {fstest.MapFS{"0001_Init.sql": file("x")}, "NNNN_name.sql"},
		"stray file":      {fstest.MapFS{"0001_a.sql": file("x"), "README.md": file("x")}, "NNNN_name.sql"},
		"empty file":      {fstest.MapFS{"0001_a.sql": file("  \n")}, "empty"},
		"sub directory":   {fstest.MapFS{"0001_a.sql": file("x"), "old/0002_b.sql": file("x")}, "directory"},
		"down migrations": {fstest.MapFS{"0001_a.up.sql": file("x")}, "NNNN_name.sql"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := LoadMigrations(tc.fsys)
			if err == nil {
				t.Fatal("LoadMigrations succeeded, want error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestLoadMigrationsEmptySetIsValid(t *testing.T) {
	got, err := LoadMigrations(fstest.MapFS{})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want no migrations and no error", got, err)
	}
}

func TestEmbeddedMigrationsAreValid(t *testing.T) {
	got, err := EmbeddedMigrations()
	if err != nil {
		t.Fatalf("EmbeddedMigrations: %v", err)
	}
	if len(got) == 0 || got[0].Version != 1 || got[0].Name != "init" {
		t.Fatalf("first embedded migration = %+v, want 0001_init", got)
	}
	for _, table := range []string{"CREATE TABLE users", "CREATE TABLE game_sessions", "CREATE TABLE catch_records"} {
		if !strings.Contains(got[0].SQL, table) {
			t.Errorf("0001_init misses %q", table)
		}
	}
}

func TestChecksumIgnoresLineEndings(t *testing.T) {
	lf := Migration{SQL: "CREATE TABLE a ();\nCREATE TABLE b ();\n"}
	crlf := Migration{SQL: "CREATE TABLE a ();\r\nCREATE TABLE b ();\r\n"}
	other := Migration{SQL: "CREATE TABLE a ();\nCREATE TABLE c ();\n"}
	if lf.Checksum() != crlf.Checksum() {
		t.Error("checksum differs between LF and CRLF line endings")
	}
	if lf.Checksum() == other.Checksum() {
		t.Error("checksum is the same for different SQL")
	}
}

func TestPendingMigrations(t *testing.T) {
	all := []Migration{{1, "a", "x"}, {2, "b", "y"}, {3, "c", "z"}}
	row := func(version int) appliedMigration {
		m := all[version-1]
		return appliedMigration{Name: m.Name, Checksum: m.Checksum()}
	}

	cases := []struct {
		name    string
		applied map[int]appliedMigration
		want    []int
		wantErr string
	}{
		{name: "fresh database", applied: map[int]appliedMigration{}, want: []int{1, 2, 3}},
		{name: "partly applied", applied: map[int]appliedMigration{1: row(1)}, want: []int{2, 3}},
		{name: "fully applied", applied: map[int]appliedMigration{1: row(1), 2: row(2), 3: row(3)}, want: nil},
		{name: "database is newer", applied: map[int]appliedMigration{1: row(1), 2: row(2), 3: row(3), 4: {Name: "d"}}, wantErr: "does not know"},
		{name: "renamed migration", applied: map[int]appliedMigration{1: {Name: "other", Checksum: all[0].Checksum()}}, wantErr: "recorded as"},
		{name: "edited migration", applied: map[int]appliedMigration{1: {Name: "a", Checksum: "stale"}}, wantErr: "edited after"},
		{name: "hole in history", applied: map[int]appliedMigration{1: row(1), 3: row(3)}, wantErr: "hole"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pendingMigrations(all, tc.applied)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want it to mention %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("pendingMigrations: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("pending = %v, want versions %v", got, tc.want)
			}
			for i, v := range tc.want {
				if got[i].Version != v {
					t.Fatalf("pending = %v, want versions %v", got, tc.want)
				}
			}
		})
	}
}
