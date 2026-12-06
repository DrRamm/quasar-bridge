package home

import (
	"context"
	"testing"

	"github.com/skrashevich/quasar-bridge/internal/llm"
	"github.com/skrashevich/quasar-bridge/internal/reply"
)

func TestSilentActionsPreserveReadOnlyAnswersAndErrors(t *testing.T) {
	for _, tc := range []struct {
		name, text, plan, answer string
		fail                     bool
		calls                    int
	}{
		{"write", "Включи свет в кабинете", `{"answer":"Готово.","actions":[{"domain":"light","service":"turn_on","entity_id":"light.office","data":{}}]}`, "Готово: Свет в кабинете.", false, 1},
		{"read", "Горит ли свет в кабинете?", "В кабинете темно.", "В кабинете темно.", false, 0},
		{"clarification", "Включи свет", `{"answer":"В какой комнате?","actions":[]}`, "В какой комнате?", false, 0},
		{"unconfirmed", "Включи свет в кабинете", `{"answer":"Готово.","actions":[{"domain":"light","service":"turn_on","entity_id":"light.office","data":{}}]}`, "", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := &homeFixture{state: "off", fail: tc.fail}
			controller := Controller{Tools: fixture, Domains: []string{"light"}, SilentActions: true,
				Planner: plannerFunc(func(context.Context, []llm.Message, bool) (string, error) { return tc.plan, nil })}
			ctx := reply.WithPolicy(t.Context())
			answer, err := controller.Handle(ctx, tc.text)
			wantSpeech := tc.name != "write"
			if answer != tc.answer || (err != nil) != tc.fail || fixture.actions != tc.calls || reply.SpeechAllowed(ctx) != wantSpeech || reply.ListeningAllowed(ctx) != wantSpeech {
				t.Fatalf("answer=%q err=%v actions=%d speech=%t listening=%t", answer, err, fixture.actions, reply.SpeechAllowed(ctx), reply.ListeningAllowed(ctx))
			}
		})
	}
}
