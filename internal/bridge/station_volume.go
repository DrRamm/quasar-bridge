package bridge

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	ioproto "github.com/skrashevich/quasar-go-genproto/proto/yandex_io/protos"
	"google.golang.org/protobuf/proto"
)

const stationMinVolume = 5

// StationVolume uses the speaker's native volume service. Writes from the
// quick spotter, voice routing and night command share the same lock.
type StationVolume struct {
	Tool              string
	mu                sync.Mutex
	quickBlockedUntil atomic.Int64
	lastChange        atomic.Int64
	lastNext          time.Time
}

func volumeStep(text string) int {
	switch normalizeDeviceCommand(text) {
	case "громче", "погромче":
		return 5
	case "тише", "потише":
		return -5
	}
	return 0
}

func nightVolumeCommand(text string) bool {
	t := normalizeDeviceCommand(text)
	return t == "спокойной ночи" || t == "доброй ночи"
}

func nextTrackCommand(text string) bool {
	text = normalizeDeviceCommand(text)
	return text == "следующий" || text == "следующий трек"
}

func (v *StationVolume) nextTrack(ctx context.Context) (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if time.Since(v.lastNext) < 800*time.Millisecond {
		return false, nil
	}
	method, err := proto.Marshal(&ioproto.Remoting_PlaybackControlCapabilityMethod{
		Method: ioproto.Remoting_PlaybackControlCapabilityMethod_NEXT.Enum(),
	})
	if err != nil {
		return false, err
	}
	if err := callQuasarCapability(ctx, "PlaybackControlCapability", 13, method); err != nil {
		return false, err
	}
	v.lastNext = time.Now()
	return true, nil
}

func (v *StationVolume) pauseQuick() func() {
	until := time.Now().Add(15 * time.Second).UnixNano()
	v.quickBlockedUntil.Store(until)
	return func() {
		v.quickBlockedUntil.CompareAndSwap(until, time.Now().Add(350*time.Millisecond).UnixNano())
	}
}

func (v *StationVolume) setNight(ctx context.Context) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, err := v.run(ctx, "set", strconv.Itoa(stationMinVolume))
	return err
}

func (v *StationVolume) adjust(ctx context.Context, step int, quick bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := time.Now()
	if quick && (now.UnixNano() < v.quickBlockedUntil.Load() || v.lastChange.Load() > now.Add(-650*time.Millisecond).UnixNano()) {
		return nil
	}
	output, err := v.run(ctx, "get")
	if err != nil {
		return err
	}
	current, err := strconv.ParseFloat(strings.TrimSpace(output), 64)
	if err != nil || math.IsNaN(current) || math.IsInf(current, 0) || current < 0 || current > 100 {
		return fmt.Errorf("invalid station volume value")
	}
	if step < 0 && current <= stationMinVolume || step > 0 && current >= 100 {
		return nil
	}
	target := min(100, max(stationMinVolume, int(math.Round(current))+step))
	_, err = v.run(ctx, "set", strconv.Itoa(target))
	return err
}

func (v *StationVolume) run(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	output, err := v.command(ctx, args...).Output()
	if err != nil {
		return "", fmt.Errorf("native volume %s: %w", args[0], err)
	}
	return string(output), nil
}

func (v *StationVolume) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, v.Tool, args...)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	return cmd
}

// RunQuickCommands has one subscription per bridge process, including when
// the speaker has no open cloud request. Neither audio nor transcripts leave it.
func (v *StationVolume) RunQuickCommands(ctx context.Context, spotter string) {
	if !filepath.IsAbs(v.Tool) || !filepath.IsAbs(spotter) {
		slog.Error("local volume helper paths must be absolute")
		return
	}
	go v.watchChanges(ctx)
	for ctx.Err() == nil {
		err := readSpotter(ctx, spotter, []string{"--volume"}, func(hit string) bool {
			if hit == "next" && volumePause(ctx, 180*time.Millisecond) && time.Now().UnixNano() >= v.quickBlockedUntil.Load() {
				if sent, err := v.nextTrack(ctx); err != nil {
					slog.Warn("native_quick_next_failed", "error", err)
				} else if sent {
					slog.Info("native_quick_next_requested")
				}
			}
			step := map[string]int{"louder": 5, "quieter": -5}[hit]
			if step != 0 && volumePause(ctx, 180*time.Millisecond) {
				if err := v.adjust(ctx, step, true); err != nil {
					slog.Warn("native_quick_volume_failed", "error", err)
				}
			}
			return ctx.Err() != nil
		})
		if ctx.Err() == nil && err != nil {
			slog.Warn("native_volume_spotter_disconnected", "error", err)
		}
		volumePause(ctx, time.Second)
	}
}

// The stock player can also act on a quick command. Its volume notification
// arrives before the delayed quick path and prevents a duplicate step.
func (v *StationVolume) watchChanges(ctx context.Context) {
	for ctx.Err() == nil {
		cmd := v.command(ctx, "watch")
		out, err := cmd.StdoutPipe()
		if err == nil && cmd.Start() == nil {
			line := bufio.NewScanner(out)
			previous := ""
			for line.Scan() {
				current := line.Text()
				if previous != "" && previous != current {
					v.lastChange.Store(time.Now().UnixNano())
				}
				previous = current
			}
			_ = cmd.Wait()
		}
		volumePause(ctx, time.Second)
	}
}

func volumePause(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
