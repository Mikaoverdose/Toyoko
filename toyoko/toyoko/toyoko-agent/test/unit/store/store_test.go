package store_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"toyoko/toyoko/toyoko-agent/internal/store"
)

func open(t *testing.T, path string) *store.Store {
	t.Helper()
	s, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDataSurvivesReopen(t *testing.T) {
	// Reopening runs the migrations again; that must not fail or lose data.
	// The path has the characters that are special in SQLite's file: URIs.
	path := filepath.Join(t.TempDir(), "a b%20c?d#e.db")
	s := open(t, path)
	want := store.Project{Name: "blog", Dir: "/srv/blog", File: "/srv/blog/compose.yaml", Adopted: true}
	if err := s.AddProject(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	if err := s.AddProject(t.Context(), want); !errors.Is(err, store.ErrExists) {
		t.Errorf("adding twice = %v, want ErrExists", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, path)
	defer s.Close()
	if got, err := s.Project(t.Context(), "blog"); err != nil || got != want {
		t.Errorf("project = %+v, %v, want %+v", got, err, want)
	}
	if _, err := s.Project(t.Context(), "shop"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("missing project = %v, want ErrNotFound", err)
	}
}

func TestOperationsArePruned(t *testing.T) {
	// Output is up to 1 MiB each, so history must not grow without limit, and
	// a busy app must not push out another app's history.
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	defer s.Close()
	if _, err := s.StartOperation(t.Context(), "quiet", "up"); err != nil {
		t.Fatal(err)
	}
	var last store.Operation
	for range 60 {
		op, err := s.StartOperation(t.Context(), "busy", "up")
		if err != nil {
			t.Fatal(err)
		}
		last = op
	}
	busy, err := s.Operations(t.Context(), "busy", 100)
	if err != nil || len(busy) != 50 || busy[0].ID != last.ID {
		t.Errorf("busy has %d operations (%v), want the newest 50", len(busy), err)
	}
	if all, err := s.Operations(t.Context(), "", 100); err != nil || len(all) != 51 {
		t.Errorf("all = %d operations (%v), want 51", len(all), err)
	}
}

func TestFinishAndInterrupt(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "t.db"))
	defer s.Close()
	done, err := s.StartOperation(t.Context(), "blog", "pull")
	if err != nil {
		t.Fatal(err)
	}
	done.Status, done.FinishedAt = store.Succeeded, time.Now()
	if err := s.FinishOperation(t.Context(), done, "pulled\n"); err != nil {
		t.Fatal(err)
	}
	cut, err := s.StartOperation(t.Context(), "blog", "up")
	if err != nil {
		t.Fatal(err)
	}
	// After a crash nothing runs anymore, so nothing may stay "running".
	if err := s.FailInterrupted(t.Context()); err != nil {
		t.Fatal(err)
	}
	if op, output, err := s.Operation(t.Context(), done.ID); err != nil || op.Status != store.Succeeded || output != "pulled\n" {
		t.Errorf("finished = %+v %q %v, want it untouched", op, output, err)
	}
	if op, output, err := s.Operation(t.Context(), cut.ID); err != nil || op.Status != store.Failed || op.FinishedAt.IsZero() || output == "" {
		t.Errorf("interrupted = %+v %q %v, want failed with a reason", op, output, err)
	}
}
