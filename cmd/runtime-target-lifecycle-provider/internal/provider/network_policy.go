package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
)

const (
	networkPolicyManagedBy    = "hnb-network-policy"
	networkPolicyPreviousSpec = "hnb.io/previous-spec"
	networkPolicyPreviousDesc = "hnb.io/previous-description"
)

func (m *KubernetesManager) applyNetworkPolicy(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	client, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	action, _ := input.Parameters["action"].(string)
	namespace, _ := input.Parameters["namespace"].(string)
	name, _ := input.Parameters["name"].(string)
	if namespace == "" || name == "" || len(namespace) > 63 || len(name) > 253 {
		return nil, invalid("network policy namespace and name are required")
	}
	if err := validateNetworkPolicyParameters(input.Parameters); err != nil {
		return nil, err
	}
	switch strings.TrimSpace(action) {
	case "apply":
		return applyNetworkPolicyResource(ctx, client, execution, input, namespace, name)
	case "delete":
		return deleteNetworkPolicyResource(ctx, client, execution, input, namespace, name)
	case "rollback":
		return rollbackNetworkPolicyResource(ctx, client, execution, input, namespace, name)
	default:
		return nil, invalid("unsupported network policy action %q", action)
	}
}

func validateNetworkPolicyParameters(parameters map[string]any) error {
	for _, direction := range []string{"ingress", "egress"} {
		raw, present := parameters[direction]
		if !present {
			continue
		}
		rules, ok := raw.([]any)
		if !ok {
			return invalid("network policy %s must be an array", direction)
		}
		for _, rawRule := range rules {
			rule, ok := rawRule.(map[string]any)
			if !ok {
				return invalid("network policy %s rule must be an object", direction)
			}
			namespace, _ := rule["namespace"].(string)
			if len(namespace) == 0 || len(namespace) > 63 {
				return invalid("network policy %s peer namespace is required", direction)
			}
			if rawPort, present := rule["port"]; present {
				port, ok := numericParameter(rawPort)
				if !ok || port < 1 || port > 65535 {
					return invalid("network policy %s port must be between 1 and 65535", direction)
				}
			}
			if rawProtocol, present := rule["protocol"]; present {
				protocol, _ := rawProtocol.(string)
				if protocol != "" && protocol != "TCP" && protocol != "UDP" && protocol != "SCTP" {
					return invalid("network policy %s protocol is unsupported", direction)
				}
			}
		}
	}
	return nil
}

func applyNetworkPolicyResource(ctx context.Context, client kubernetes.Interface, execution ExecutionContext, input LifecycleInput, namespace, name string) (map[string]string, error) {
	policy := desiredNetworkPolicy(execution, input, namespace, name)
	existing, err := client.NetworkingV1().NetworkPolicies(namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		created, err := client.NetworkingV1().NetworkPolicies(namespace).Create(ctx, policy, metav1.CreateOptions{})
		if err != nil {
			return nil, targetError("create network policy", err)
		}
		return map[string]string{"action": "networkpolicy.created", "namespace": namespace, "name": name, "uid": string(created.UID)}, nil
	}
	if err != nil {
		return nil, targetError("get network policy", err)
	}
	if existing.Labels["hnb.io/managed-by"] != networkPolicyManagedBy {
		return nil, fail(409, ErrorResourceConflict, false, "network policy is not owned by the network policy provider")
	}
	previousSpec, err := json.Marshal(existing.Spec)
	if err != nil {
		return nil, fail(500, ErrorInvalidRequest, false, "encode previous network policy spec")
	}
	policy.Annotations[networkPolicyPreviousSpec] = base64.StdEncoding.EncodeToString(previousSpec)
	policy.Annotations[networkPolicyPreviousDesc] = existing.Annotations["hnb.io/description"]
	policy.ResourceVersion = existing.ResourceVersion
	policy.UID = existing.UID
	updated, err := client.NetworkingV1().NetworkPolicies(namespace).Update(ctx, policy, metav1.UpdateOptions{})
	if err != nil {
		return nil, targetError("update network policy", err)
	}
	return map[string]string{"action": "networkpolicy.updated", "namespace": namespace, "name": name, "uid": string(updated.UID)}, nil
}

func rollbackNetworkPolicyResource(ctx context.Context, client kubernetes.Interface, execution ExecutionContext, input LifecycleInput, namespace, name string) (map[string]string, error) {
	existing, err := client.NetworkingV1().NetworkPolicies(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get network policy", err)
	}
	if existing.Labels["hnb.io/managed-by"] != networkPolicyManagedBy {
		return nil, fail(409, ErrorResourceConflict, false, "network policy is not owned by the network policy provider")
	}
	expectedUID, _ := input.Parameters["expectedUID"].(string)
	if expectedUID == "" || string(existing.UID) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "network policy UID does not match")
	}
	encoded := existing.Annotations[networkPolicyPreviousSpec]
	if encoded == "" {
		return nil, fail(409, ErrorResourceConflict, false, "network policy has no previous revision")
	}
	previousBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fail(409, ErrorResourceConflict, false, "previous network policy revision is invalid")
	}
	var previous networkingv1.NetworkPolicySpec
	if err := json.Unmarshal(previousBytes, &previous); err != nil {
		return nil, fail(409, ErrorResourceConflict, false, "previous network policy revision cannot be decoded")
	}
	currentBytes, err := json.Marshal(existing.Spec)
	if err != nil {
		return nil, fail(500, ErrorInvalidRequest, false, "encode current network policy spec")
	}
	updated := existing.DeepCopy()
	updated.Spec = previous
	updated.Annotations[networkPolicyPreviousSpec] = base64.StdEncoding.EncodeToString(currentBytes)
	updated.Annotations[networkPolicyPreviousDesc] = existing.Annotations["hnb.io/description"]
	if previousDescription := existing.Annotations[networkPolicyPreviousDesc]; previousDescription != "" {
		updated.Annotations["hnb.io/description"] = previousDescription
	} else {
		delete(updated.Annotations, "hnb.io/description")
	}
	updated.Annotations["hnb.io/operation-id"] = execution.OperationID
	updated.Annotations["hnb.io/step-id"] = execution.StepID
	result, err := client.NetworkingV1().NetworkPolicies(namespace).Update(ctx, updated, metav1.UpdateOptions{})
	if err != nil {
		return nil, targetError("rollback network policy", err)
	}
	return map[string]string{"action": "networkpolicy.rolled-back", "namespace": namespace, "name": name, "uid": string(result.UID)}, nil
}

func deleteNetworkPolicyResource(ctx context.Context, client kubernetes.Interface, execution ExecutionContext, input LifecycleInput, namespace, name string) (map[string]string, error) {
	existing, err := client.NetworkingV1().NetworkPolicies(namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return map[string]string{"action": "networkpolicy.deleted", "namespace": namespace, "name": name, "replay": "true"}, nil
	}
	if err != nil {
		return nil, targetError("get network policy", err)
	}
	if existing.Labels["hnb.io/managed-by"] != networkPolicyManagedBy {
		return nil, fail(409, ErrorResourceConflict, false, "network policy is not owned by the network policy provider")
	}
	expectedUID, _ := input.Parameters["expectedUID"].(string)
	if expectedUID == "" || string(existing.UID) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "network policy UID does not match")
	}
	if err := client.NetworkingV1().NetworkPolicies(namespace).Delete(ctx, name, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &existing.UID}}); err != nil && !apierrors.IsNotFound(err) {
		return nil, targetError("delete network policy", err)
	}
	_ = execution
	return map[string]string{"action": "networkpolicy.deleted", "namespace": namespace, "name": name, "uid": expectedUID}, nil
}

func desiredNetworkPolicy(execution ExecutionContext, input LifecycleInput, namespace, name string) *networkingv1.NetworkPolicy {
	policy := &networkingv1.NetworkPolicy{
		TypeMeta: metav1.TypeMeta{APIVersion: "networking.k8s.io/v1", Kind: "NetworkPolicy"},
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: namespace,
			Labels: map[string]string{
				"hnb.io/managed-by": networkPolicyManagedBy,
				"hnb.io/tenant-id":  execution.TenantID,
				"hnb.io/target-id":  input.TargetID,
			},
			Annotations: map[string]string{
				"hnb.io/operation-id": execution.OperationID,
				"hnb.io/step-id":      execution.StepID,
			},
		},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{MatchLabels: stringMapParameter(input.Parameters["podSelector"])},
			PolicyTypes: policyTypesParameter(input.Parameters["policyTypes"]),
			Ingress:     policyIngressRules(input.Parameters["ingress"]),
			Egress:      policyEgressRules(input.Parameters["egress"]),
		},
	}
	if description, _ := input.Parameters["description"].(string); description != "" {
		policy.Annotations["hnb.io/description"] = description
	}
	return policy
}

func stringMapParameter(value any) map[string]string {
	raw, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	result := make(map[string]string, len(raw))
	for key, item := range raw {
		if text, ok := item.(string); ok {
			result[key] = text
		}
	}
	return result
}

func policyTypesParameter(value any) []networkingv1.PolicyType {
	raw, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]networkingv1.PolicyType, 0, len(raw))
	for _, item := range raw {
		if text, ok := item.(string); ok && (text == "Ingress" || text == "Egress") {
			result = append(result, networkingv1.PolicyType(text))
		}
	}
	return result
}

func policyIngressRules(value any) []networkingv1.NetworkPolicyIngressRule {
	raw, _ := value.([]any)
	result := make([]networkingv1.NetworkPolicyIngressRule, 0, len(raw))
	for _, item := range raw {
		rule, ok := item.(map[string]any)
		if !ok {
			continue
		}
		namespace, _ := rule["namespace"].(string)
		peer := networkingv1.NetworkPolicyPeer{NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"kubernetes.io/metadata.name": namespace}}}
		entry := networkingv1.NetworkPolicyIngressRule{From: []networkingv1.NetworkPolicyPeer{peer}}
		if port := policyPort(rule); port != nil {
			entry.Ports = []networkingv1.NetworkPolicyPort{*port}
		}
		result = append(result, entry)
	}
	return result
}

func policyEgressRules(value any) []networkingv1.NetworkPolicyEgressRule {
	raw, _ := value.([]any)
	result := make([]networkingv1.NetworkPolicyEgressRule, 0, len(raw))
	for _, item := range raw {
		rule, ok := item.(map[string]any)
		if !ok {
			continue
		}
		namespace, _ := rule["namespace"].(string)
		peer := networkingv1.NetworkPolicyPeer{NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"kubernetes.io/metadata.name": namespace}}}
		entry := networkingv1.NetworkPolicyEgressRule{To: []networkingv1.NetworkPolicyPeer{peer}}
		if port := policyPort(rule); port != nil {
			entry.Ports = []networkingv1.NetworkPolicyPort{*port}
		}
		result = append(result, entry)
	}
	return result
}

func policyPort(rule map[string]any) *networkingv1.NetworkPolicyPort {
	number, ok := numericParameter(rule["port"])
	if !ok || number < 1 || number > 65535 {
		return nil
	}
	protocol := corev1.ProtocolTCP
	if text, _ := rule["protocol"].(string); text == "UDP" || text == "SCTP" {
		protocol = corev1.Protocol(text)
	}
	port := intstr.FromInt(int(number))
	return &networkingv1.NetworkPolicyPort{Protocol: &protocol, Port: &port}
}

func numericParameter(value any) (int64, bool) {
	switch typed := value.(type) {
	case float64:
		return int64(typed), typed == float64(int64(typed))
	case int64:
		return typed, true
	case int:
		return int64(typed), true
	case string:
		parsed, err := strconv.ParseInt(typed, 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}
