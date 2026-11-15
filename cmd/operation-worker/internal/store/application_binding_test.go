package store

import (
	"testing"

	"github.com/F31/hnb/cmd/operation-worker/internal/engine"
)

func TestApplicationBindingStatus(t *testing.T) {
	cases := []struct {
		status engine.OperationStatus
		opType string
		want   string
	}{
		{engine.StatusSucceeded, "deploy", "Deploying"},
		{engine.StatusSucceeded, "upgrade", "Deploying"},
		{engine.StatusSucceeded, "rollback", "Deploying"},
		{engine.StatusSucceeded, "delete", "Deleted"},
		{engine.StatusFailed, "deploy", "Failed"},
		{engine.StatusCancelled, "delete", "Failed"},
		{engine.StatusInProgress, "deploy", ""},
		{engine.StatusPendingApproval, "deploy", ""},
	}
	for _, tc := range cases {
		if got := applicationBindingStatus(tc.status, tc.opType); got != tc.want {
			t.Fatalf("applicationBindingStatus(%s, %s) = %q, want %q", tc.status, tc.opType, got, tc.want)
		}
	}
}
