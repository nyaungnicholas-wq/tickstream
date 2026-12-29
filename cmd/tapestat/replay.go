package main

import (
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/nyaungnicholas-wq/tickstream/internal/capture"
)

func replay(dir, id string, out io.Writer, waitUntil func(time.Time)) error {
	runs, err := capture.Runs(dir)
	if err != nil {
		return err
	}
	if len(runs) == 0 {
		return fmt.Errorf("no capture runs found in %s", dir)
	}
	if id == "" && len(runs) > 1 {
		return fmt.Errorf("multiple runs in %s, select one with -run", dir)
	}
	for _, run := range runs {
		if id != "" && id != run.RunID {
			continue
		}
		enc := json.NewEncoder(out)
		var first, start time.Time
		rep, err := capture.ReplayRun(dir, run.RunID, func(r capture.Record) error {
			// Absolute deadlines keep slow writes from shifting later events.
			if start.IsZero() {
				first, start = r.Wall, time.Now()
			}
			waitUntil(start.Add(r.Wall.Sub(first)))
			return enc.Encode(capture.StreamRecord{RunID: run.RunID, Depth: run.Header.Depth, Record: r})
		})
		if err != nil {
			return err
		}
		if rep.Truncated {
			return fmt.Errorf("run %s has a truncated tail", run.RunID)
		}
		return nil
	}
	return fmt.Errorf("run %q not found in %s", id, dir)
}
