package store

import (
	"encoding/json"
	"testing"
)

func TestWithOutboxTraceIDStampsFollowUpEvent(t *testing.T) {
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	stamped := withOutboxTraceID(map[string]any{"operationId": "op-1"}, traceID)
	raw, err := json.Marshal(stamped)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["traceId"] != traceID || payload["operationId"] != "op-1" {
		t.Fatalf("stamped payload = %#v", payload)
	}
}
