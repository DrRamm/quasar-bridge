package bridge

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestStationVolumeCommandMatchesWholePhrase(t *testing.T) {
	for phrase, want := range map[string]int{"Алиса, громче!": 5, "Яндекс, потише": -5, "скажи громче": 0, "не громче": 0} {
		if got := volumeStep(phrase); got != want {
			t.Errorf("volumeStep(%q) = %d, want %d", phrase, got, want)
		}
	}
	if !nightVolumeCommand("Алиса, спокойной ночи!") || nightVolumeCommand("Скажи спокойной ночи") {
		t.Fatal("night volume must be an exact command")
	}
}

func TestNativeNextTrackCommandMatchesWholePhrase(t *testing.T) {
	engine := &Engine{Volume: &StationVolume{}}
	for _, phrase := range []string{"следующий", "Алиса, следующий трек!"} {
		decision := engine.Decide(t.Context(), phrase)
		if decision.Route != "station_next_track" {
			t.Errorf("unexpected route for %q: %s", phrase, decision.Route)
		}
	}
	for _, phrase := range []string{"следующий вопрос", "не включай следующий трек"} {
		if nextTrackCommand(phrase) {
			t.Errorf("unexpected track change for %q", phrase)
		}
	}
}

func TestNativeNextTrackIgnoresDuplicateHit(t *testing.T) {
	controls := &StationVolume{lastNext: time.Now()}
	if sent, err := controls.nextTrack(t.Context()); sent || err != nil {
		t.Fatalf("duplicate produced sent=%t, err=%v", sent, err)
	}
}

func TestStationVolumeNightKeepsOriginalRoute(t *testing.T) {
	dir := t.TempDir()
	tool := filepath.Join(dir, "volume")
	log := filepath.Join(dir, "calls")
	if err := os.WriteFile(tool, []byte("#!/bin/sh\nif [ \"$1\" = get ]; then echo 20; exit; fi\necho \"$*\" >> '"+log+"'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	volume := &StationVolume{Tool: tool}
	if err := volume.adjust(ctx, -5, false); err != nil {
		t.Fatal(err)
	}
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cloud := false
	n := NewNative(ctx, func(context.Context, websocket.MessageType, []byte) error { cloud = true; return nil }, nil,
		resolverFunc(func(context.Context, string) (Resolution, error) { return Resolution{Route: "yandex"}, nil }))
	n.Volume = volume
	p := &nativeRequest{ctx: pctx, cancel: cancel, id: "night", text: "Спокойной ночи", final: true, recognized: true}
	n.maybeResolve(p)
	n.wg.Wait()
	raw, err := os.ReadFile(log)
	if err != nil || strings.TrimSpace(string(raw)) != "set 15\nset 5" || !cloud {
		t.Fatalf("volume calls %q, read error %v, original route continued %t", raw, err, cloud)
	}
}
