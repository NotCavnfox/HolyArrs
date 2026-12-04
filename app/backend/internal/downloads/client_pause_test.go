package downloads

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestTransmissionPausesAndResumesOwnTorrent(t *testing.T) {
	c, f := newTransmissionHarness(t, true)
	ctx := context.Background()
	e := c.engine.(*Transmission)
	e.category = "holyarrs"
	if _, err := e.Add(ctx, c.release); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		act  func(context.Context, string) error
		want string
	}{{e.PauseItem, StatePaused}, {e.ResumeItem, StateDownloading}} {
		if err := step.act(ctx, strings.ToUpper(hash)); err != nil {
			t.Fatal(err)
		}
		if j, err := e.Get(ctx, hash); err != nil || j.State != step.want {
			t.Fatalf("state %q, %v; want %q", j.State, err, step.want)
		}
	}
	if err := e.PauseItem(ctx, strings.Repeat("0", 40)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown torrent: %v", err)
	}
	f.mu.Lock()
	f.items[hash]["labels"] = []string{"personal"}
	f.mu.Unlock()
	if err := e.PauseItem(ctx, hash); !errors.Is(err, ErrNotOurs) {
		t.Fatalf("another app's torrent: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.items[hash]["status"] != 4 {
		t.Fatal("another app's torrent was paused")
	}
}

func TestDelugePausesOnlyOwnTorrent(t *testing.T) {
	torrent := fakeDelugeTorrent("Downloading", 25)
	torrent["label"] = "movies"
	f := &fakeDeluge{connected: true, labels: map[string]bool{"movies": true, "another-app": true}, torrents: map[string]map[string]any{delugeHash: torrent}}
	d := NewDeluge(startDeluge(t, f), f.password, nil)
	d.Category = "movies"
	ctx := context.Background()
	sent := func(method string) []any {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, c := range f.calls {
			if c.Method == method {
				return c.Params
			}
		}
		return nil
	}
	if err := d.PauseItem(ctx, delugeHash); err != nil {
		t.Fatal(err)
	}
	if err := d.ResumeItem(ctx, delugeHash); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"core.pause_torrent", "core.resume_torrent"} {
		if p := sent(m); len(p) != 1 || len(p[0].([]any)) != 1 || p[0].([]any)[0] != delugeHash {
			t.Fatalf("%s params = %#v, want a list of the one hash", m, p)
		}
	}
	f.mu.Lock()
	torrent["label"] = "another-app"
	f.calls = nil
	f.mu.Unlock()
	if err := d.PauseItem(ctx, delugeHash); !errors.Is(err, ErrNotOurs) {
		t.Fatalf("another app's torrent: %v", err)
	}
	if sent("core.pause_torrent") != nil {
		t.Fatal("paused another app's torrent")
	}
}
