package core

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/nats-io/nats.go/jetstream"
)

type ProviderBindingResultStore interface {
	GetByClusterAndProvider(string, string) (*ProviderBinding, error)
	UpdatePhase(string, ProviderPhase, int, string) error
	Delete(string) error
}

type networkProviderResult struct {
	OperationID string `json:"operation_id"`
	Status      string `json:"status"`
	Provider    string `json:"provider"`
	Error       string `json:"error"`
}

// StartProviderBindingResultConsumer updates provider_bindings from the
// network provider JetStream results. Without it, a successfully installed CNI
// binding would stay in `installing` forever and the reconciler would never
// start health checks.
func StartProviderBindingResultConsumer(ctx context.Context, js jetstream.JetStream, store ProviderBindingResultStore) error {
	for {
		consumer, err := js.CreateOrUpdateConsumer(ctx, "NETWORK", jetstream.ConsumerConfig{
			Name:          "provider-binding-results",
			Durable:       "provider-binding-results",
			AckPolicy:     jetstream.AckExplicitPolicy,
			MaxDeliver:    3,
			BackOff:       []time.Duration{5 * time.Second, 30 * time.Second},
			FilterSubject: "hnb.network.*.*.result",
		})
		if err == nil {
			cc, cerr := consumer.Consume(func(msg jetstream.Msg) {
				if err := applyProviderBindingResult(msg.Data(), store); err != nil {
					log.Printf("[provider-bindings] apply result: %v", err)
					msg.Nak()
					return
				}
				msg.Ack()
			})
			if cerr != nil {
				return fmt.Errorf("consume binding results: %w", cerr)
			}
			<-ctx.Done()
			cc.Stop()
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(2 * time.Second):
		}
	}
}

func applyProviderBindingResult(data []byte, store ProviderBindingResultStore) error {
	var result networkProviderResult
	if err := json.Unmarshal(data, &result); err != nil {
		return fmt.Errorf("decode network result: %w", err)
	}
	clusterID, action, ok := parseBindingOperation(result.OperationID, result.Provider)
	if !ok {
		return nil
	}
	binding, err := store.GetByClusterAndProvider(clusterID, result.Provider)
	if err != nil {
		return fmt.Errorf("get binding: %w", err)
	}
	if result.Status == "succeeded" {
		if action == PhaseUninstalling {
			return store.Delete(binding.ID)
		}
		return store.UpdatePhase(binding.ID, PhaseReady, 0, "")
	}
	message := result.Error
	if message == "" {
		message = "network provider operation failed"
	}
	if len(message) > 500 {
		message = message[:500]
	}
	phase := PhaseDegraded
	if action == PhaseUninstalling {
		phase = PhaseUninstalling
	}
	return store.UpdatePhase(binding.ID, phase, binding.HealthFailures, message)
}

func parseBindingOperation(operationID, provider string) (string, ProviderPhase, bool) {
	if provider == "" {
		return "", "", false
	}
	for prefix, action := range map[string]ProviderPhase{
		"reconciler-install-":   PhaseInstalling,
		"reconciler-repair-":    PhaseDegraded,
		"reconciler-uninstall-": PhaseUninstalling,
	} {
		if !strings.HasPrefix(operationID, prefix) {
			continue
		}
		rest := strings.TrimPrefix(operationID, prefix)
		if !strings.HasSuffix(rest, "-"+provider) {
			return "", "", false
		}
		clusterID := strings.TrimSuffix(rest, "-"+provider)
		if clusterID == "" {
			return "", "", false
		}
		return clusterID, action, true
	}
	return "", "", false
}
