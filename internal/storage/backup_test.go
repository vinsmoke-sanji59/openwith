package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sample() *Snapshot {
	return &Snapshot{
		Version: SnapshotVersion,
		Created: time.Now(),
		OS:      "27.2.1",
		Entries: []Entry{
			{Target: "extension:md", Kind: "extension", Value: "md", Handler: "com.apple.dt.Xcode", Readable: true},
			{Target: "uti:public.log", Kind: "uti", Value: "public.log", Readable: true},
		},
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "snap.json")
	if err := Save(path, sample()); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("perm = %v, want 0600", st.Mode().Perm())
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 2 || got.Entries[0].Handler != "com.apple.dt.Xcode" {
		t.Fatalf("unexpected snapshot: %+v", got)
	}
}

func TestLoadRejectsBadVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	os.WriteFile(path, []byte(`{"version":99,"entries":[{"target":"extension:md","kind":"extension","value":"md","handler":"x","readable":true}]}`), 0o600)
	if _, err := Load(path); err == nil {
		t.Fatal("expected version error")
	}
}

func TestLoadRejectsBrokenJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.json")
	os.WriteFile(path, []byte(`{not json`), 0o600)
	if _, err := Load(path); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestRestorable(t *testing.T) {
	cases := []struct {
		e    Entry
		want bool
	}{
		{Entry{Handler: "a.b.c", Readable: true}, true},
		{Entry{Handler: "", Readable: true}, false},
		{Entry{Handler: "a.b.c", Readable: false}, false},
	}
	for _, c := range cases {
		got, _ := c.e.Restorable()
		if got != c.want {
			t.Errorf("%+v => %v, want %v", c.e, got, c.want)
		}
	}
}

func TestValidateRejectsEmpty(t *testing.T) {
	if err := (&Snapshot{Version: SnapshotVersion}).Validate(); err == nil {
		t.Fatal("expected empty error")
	}
}

func TestSaveFillsVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "noversion.json")
	s := &Snapshot{Entries: []Entry{
		{Target: "extension:md", Kind: "extension", Value: "md", Handler: "a.b", Readable: true},
	}}
	if s.Version != 0 {
		t.Fatal("precondition")
	}
	if err := Save(path, s); err != nil {
		t.Fatalf("零版本快照应自动补齐版本: %v", err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != SnapshotVersion {
		t.Errorf("version = %d, want %d", got.Version, SnapshotVersion)
	}
}
