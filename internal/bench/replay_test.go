package bench

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/nyaungnicholas-wq/tickstream/internal/capture"
	"github.com/nyaungnicholas-wq/tickstream/internal/model"
)

func replayLines(t *testing.T, records ...capture.StreamRecord) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, rec := range records {
		if err := enc.Encode(rec); err != nil {
			t.Fatal(err)
		}
	}
	return &buf
}

func TestReplayBookEvents(t *testing.T) {
	record := func(ev model.Event) capture.StreamRecord {
		return capture.StreamRecord{
			RunID: "a", Depth: 10,
			Record: capture.Record{Wall: time.Unix(1, 0), Event: ev},
		}
	}
	events := generateEvents(2)
	first, last := record(events[0]), record(events[1])
	trade := record(model.Event{Venue: model.Kraken, Kind: model.KindTrade, Symbol: "BTC/USD"})
	second := record(model.Event{Venue: model.Coinbase, Kind: model.KindSnapshot, Symbol: "BTC-USD"})
	stream := replayLines(t, first, trade, second, last)
	hist, err := RunApply(ApplyConfig{Rate: 5000, Samples: 2, Warmup: 1, Replay: stream})
	if err != nil {
		t.Fatal(err)
	}
	if hist.TotalCount() != 2 {
		t.Fatalf("got %d samples, want 2", hist.TotalCount())
	}

	gap, different, resized, unknown := last, last, last, last
	gap.Gap = 1
	different.RunID = "b"
	resized.Depth++
	unknown.Event.Kind = 255
	for name, input := range map[string]*bytes.Buffer{
		"short":    replayLines(t, first, trade),
		"gap":      replayLines(t, first, gap),
		"mixed":    replayLines(t, first, different),
		"depth":    replayLines(t, first, resized),
		"kind":     replayLines(t, first, unknown),
		"missing":  replayLines(t, capture.StreamRecord{}),
		"unseeded": replayLines(t, second, last),
		"invalid":  bytes.NewBufferString("bad JSON"),
	} {
		if _, err := loadFeed(input, 2); err == nil {
			t.Errorf("accepted %s replay", name)
		}
	}
}
