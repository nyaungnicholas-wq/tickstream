package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/nyaungnicholas-wq/tickstream/internal/capture"
	"github.com/nyaungnicholas-wq/tickstream/internal/model"
)

func writeTape(t *testing.T, dir, id string) {
	t.Helper()
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	w, err := capture.NewWriter(capture.Config{
		Dir: dir, RunID: id, Depth: 25, MaxBytes: 1, // exercise rotated files
		Now: func() time.Time {
			clock = clock.Add(3 * time.Second)
			return clock
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []model.EventKind{model.KindSnapshot, model.KindTrade, model.KindUpdate} {
		w.Offer(model.Event{Kind: kind, Symbol: "EXAMPLE"})
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestReplayDeadlines(t *testing.T) {
	dir := t.TempDir()
	writeTape(t, dir, "one")
	var out bytes.Buffer
	var due []time.Time
	if err := replay(dir, "", &out, func(d time.Time) { due = append(due, d) }); err != nil {
		t.Fatal(err)
	}
	if len(due) != 3 || bytes.Count(out.Bytes(), []byte("\n")) != 3 {
		t.Fatalf("expected three records, got %d deadlines and %q", len(due), &out)
	}
	dec := json.NewDecoder(&out)
	var first time.Time
	for i, kind := range []model.EventKind{model.KindSnapshot, model.KindTrade, model.KindUpdate} {
		var rec capture.StreamRecord
		if err := dec.Decode(&rec); err != nil {
			t.Fatal(err)
		}
		if rec.RunID != "one" || rec.Depth != 25 || rec.Event.Kind != kind || rec.Event.Symbol != "EXAMPLE" {
			t.Fatalf("unexpected record %d: %+v", i, rec)
		}
		if i == 0 {
			first = rec.Wall
		}
		if due[i].Sub(due[0]) != rec.Wall.Sub(first) {
			t.Fatalf("event %d not scheduled at its recorded offset", i)
		}
	}
}

func TestReplaySelectsOneRun(t *testing.T) {
	dir := t.TempDir()
	writeTape(t, dir, "a")
	writeTape(t, dir, "b")
	wait := func(time.Time) {}
	for _, id := range []string{"", "missing"} {
		if err := replay(dir, id, io.Discard, wait); err == nil {
			t.Fatalf("expected run selection error for %q", id)
		}
	}
	var out bytes.Buffer
	if err := replay(dir, "b", &out, wait); err != nil {
		t.Fatal(err)
	}
	if bytes.Count(out.Bytes(), []byte(`"RunID":"b"`)) != 3 {
		t.Fatalf("unexpected selection: %s", &out)
	}
	if err := replay(dir, "a", failedWriter{}, wait); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected write error, got %v", err)
	}
}

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
