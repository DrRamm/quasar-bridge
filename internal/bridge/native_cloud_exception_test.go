package bridge

import (
	"context"
	"testing"
	"time"

	"github.com/coder/websocket"
	request "github.com/skrashevich/quasar-go-genproto/proto/alice/protos/api/alicekit/events/alice_request"
	header "github.com/skrashevich/quasar-go-genproto/proto/alice/protos/api/alicekit/events/common/event_header"
	continuation "github.com/skrashevich/quasar-go-genproto/proto/alice/protos/api/alicekit/events/continue_request"
	exception "github.com/skrashevich/quasar-go-genproto/proto/alice/protos/api/alicekit/events/event_exception"
	client "github.com/skrashevich/quasar-go-genproto/proto/alice/protos/api/alicekit/protocol/client"
	server "github.com/skrashevich/quasar-go-genproto/proto/alice/protos/api/alicekit/protocol/server"

	"quasarbridge/internal/wire"
)

func TestGatedCloudExceptionWaitsForExecutor(t *testing.T) {
	for _, route := range []string{"home", "yandex"} {
		t.Run(route, func(t *testing.T) {
			ctx := t.Context()
			var received, sent []string
			n := NewNative(ctx, func(_ context.Context, _ websocket.MessageType, raw []byte) error {
				sent = append(sent, wire.Decode(raw, wire.ClientToServer).Kind())
				return nil
			}, func(_ context.Context, _ websocket.MessageType, raw []byte) error {
				received = append(received, wire.Decode(raw, wire.ServerToClient).Kind())
				return nil
			}, resolverFunc(func(context.Context, string) (Resolution, error) {
				return Resolution{Route: route}, nil
			}))
			defer n.Close()
			pctx, cancel := context.WithCancel(ctx)
			const requestID = "application-id"
			p := &nativeRequest{id: "message-id", text: "выключи свет в гардеробной", ctx: pctx, cancel: cancel, gated: true, final: true, recognized: true,
				request: &request.TAliceRequestProto{Header: &request.TAliceRequestProto_THeader{RequestId: new(requestID)}},
				expires: time.AfterFunc(time.Hour, func() {})}
			n.requests[p.id] = p
			cloud := aa(&server.TServerMessage{Message: &server.TServerMessage_Event{Event: &server.TServerMessage_TEvent{
				Header: &header.TEventHeader{RefMessageId: requestID},
				Event:  &server.TServerMessage_TEvent_EventException{EventException: &exception.TEventException{}},
			}}})
			if err := n.Server(ctx, websocket.MessageBinary, cloud); err != nil || len(received) != 0 {
				t.Fatalf("cloud exception escaped before routing: %v, %v", received, err)
			}
			cont := aa(&client.TClientMessage{Message: &client.TClientMessage_Event{Event: &client.TClientMessage_TEvent{
				Header: &header.TEventHeader{MessageId: "continue"},
				Event:  &client.TClientMessage_TEvent_ContinueRequest{ContinueRequest: &continuation.TContinueRequest{RequestMessageId: requestID}},
			}}})
			if err := n.Client(ctx, websocket.MessageBinary, cont); err != nil {
				t.Fatal(err)
			}
			n.wg.Wait()
			if route == "home" {
				if len(received) != 1 || received[0] != "AliceResponse" || len(sent) != 1 || sent[0] != "CancelRequest" {
					t.Fatalf("local route: received %v, sent %v", received, sent)
				}
			} else if len(received) != 1 || received[0] != "EventException" || len(sent) != 0 {
				t.Fatalf("cloud route: received %v, sent %v", received, sent)
			}
		})
	}
}
