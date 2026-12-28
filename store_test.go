package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/ph-export-sales-vat-zero-rating/internal/zerorate"
)

func TestEmptyDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a cut-off, empty data file opened as a new register")
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	name := func() (n string) { s.Read(func(r *zerorate.Register) { n = r.Claimant.Name }); return }
	rename := func(to string, fail error) error {
		return s.Write(func(r *zerorate.Register) error { r.Claimant.Name = to; return fail })
	}
	if err := rename("Good", nil); err != nil {
		t.Fatal(err)
	}
	if err := rename("Rejected", errors.New("no")); err == nil || name() != "Good" {
		t.Fatalf("a rejected edit left %q in memory (err %v)", name(), err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // the folder is now a file, so every save fails
		t.Fatal(err)
	}
	if err := rename("Unsaved", nil); err == nil || name() != "Good" {
		t.Fatalf("a failed save left %q in memory (err %v)", name(), err)
	}
}

func TestCutOffFileIsRefusedAndSavedFileReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claim.json")
	if err := os.WriteFile(path, []byte(`{"claimant":{"name":"Cut`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a cut-off data file opened")
	}
	os.Remove(path)
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(r *zerorate.Register) error { r.Claimant.Name = "Kept"; return nil }); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v, want 0600", info.Mode().Perm())
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(r *zerorate.Register) {
		if r.Claimant.Name != "Kept" {
			t.Errorf("reopened name %q", r.Claimant.Name)
		}
	})
}

// Review: "null", "{}" or another program's file opened as an empty claim file,
// and the next save would have overwritten it.
func TestFileWithNoClaimIsRefused(t *testing.T) {
	for _, body := range []string{"null", "{}", `{"entries":[]}`} {
		path := filepath.Join(t.TempDir(), "claim.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s opened as a claim file", body)
		}
	}
}
