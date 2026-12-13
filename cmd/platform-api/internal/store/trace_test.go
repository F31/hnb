package store

import (
	"encoding/json"
	"testing"
)

func TestWithOutboxTraceIDStampsCommandPayload(t *testing.T) {
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	stamped := withOutboxTraceID(map[string]any{
		"operationId": "op-1",
		"stepId":      "step-1",
	}, traceID)
	raw, err := json.Marshal(stamped)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["traceId"] != traceID {
		t.Fatalf("traceId = %#v, want %q", payload["traceId"], traceID)
	}
	if payload["operationId"] != "op-1" || payload["stepId"] != "step-1" {
		t.Fatalf("original payload lost: %#v", payload)
	}
}

func TestWithOutboxTraceIDDoesNotInventTrace(t *testing.T) {
	payload := map[string]any{"stepId": "step-1"}
	if got := withOutboxTraceID(payload, ""); len(got.(map[string]any)) != 1 {
		t.Fatalf("untraced payload changed: %#v", got)
	}
}
