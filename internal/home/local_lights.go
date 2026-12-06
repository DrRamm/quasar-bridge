package home

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"quasarbridge/internal/reply"
)

func (c *Controller) tryLocalLights(ctx context.Context, text string) (string, bool, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 512 {
		return "", false, nil
	}
	start := time.Now()
	raw, err := c.Tools.Call(ctx, "ha_call_service", map[string]any{
		"domain": "voice_normalizer", "service": "bridge_light",
		"data": map[string]any{"text": text}, "wait": false, "return_response": true,
	})
	if err != nil {
		return "", false, fmt.Errorf("local light command could not be confirmed: %w", err)
	}
	var result struct {
		ServiceResponse struct {
			Handled  *bool   `json:"handled"`
			Executed bool    `json:"executed"`
			Speech   *string `json:"speech"`
		} `json:"service_response"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.ServiceResponse.Handled == nil {
		return "", false, errors.New("local light command returned no definite result")
	}
	if !*result.ServiceResponse.Handled {
		return "", false, nil
	}
	if result.ServiceResponse.Speech == nil {
		return "", false, errors.New("local light command returned no speech field")
	}
	if c.SilentActions && result.ServiceResponse.Executed {
		reply.SuppressSpeech(ctx)
		reply.SuppressListening(ctx)
	}
	slog.Info("home_local_light", "elapsed_ms", time.Since(start).Milliseconds())
	return *result.ServiceResponse.Speech, true, nil
}
