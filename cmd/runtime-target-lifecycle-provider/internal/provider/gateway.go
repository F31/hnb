package provider

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	gatewayManagedBy    = "hnb-gateway"
	gatewayPreviousSpec = "hnb.io/previous-spec"
	gatewayPreviousDesc = "hnb.io/previous-description"
)

var (
	gatewayClassGVR   = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gatewayclasses"}
	gatewayGVR        = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "gateways"}
	httpRouteGVR      = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1", Resource: "httproutes"}
	referenceGrantGVR = schema.GroupVersionResource{Group: "gateway.networking.k8s.io", Version: "v1beta1", Resource: "referencegrants"}
)

func (m *KubernetesManager) dynamicClient(execution ExecutionContext) (dynamic.Interface, error) {
	restConfig, err := clientcmd.RESTConfigFromKubeConfig([]byte(execution.Inputs["_resolvedSecretContent"].(string)))
	if err != nil {
		return nil, fail(400, ErrorInvalidRequest, false, "invalid kubeconfig: %v", err)
	}
	dyn, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, fail(400, ErrorInvalidRequest, false, "create dynamic client: %v", err)
	}
	return dyn, nil
}

func (m *KubernetesManager) applyGateway(ctx context.Context, execution ExecutionContext, input LifecycleInput) (map[string]string, error) {
	action, _ := input.Parameters["action"].(string)
	resourceKind, _ := input.Parameters["resourceKind"].(string)
	namespace, _ := input.Parameters["namespace"].(string)
	name, _ := input.Parameters["name"].(string)
	if namespace == "" || name == "" || len(namespace) > 63 || len(name) > 253 {
		return nil, invalid("gateway resource namespace and name are required")
	}
	typed, err := m.k8sClient(ctx, execution, input)
	if err != nil {
		return nil, err
	}
	restConfig, err := clientcmd.RESTConfigFromKubeConfig([]byte(execution.Inputs["_resolvedSecretContent"].(string)))
	if err != nil {
		return nil, fail(400, ErrorInvalidRequest, false, "invalid kubeconfig: %v", err)
	}
	dyn, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, fail(400, ErrorInvalidRequest, false, "create gateway client: %v", err)
	}
	switch resourceKind {
	case "Gateway":
		return gatewayResource(ctx, typed, dyn, execution, input, action, namespace, name)
	case "HTTPRoute":
		return httpRouteResource(ctx, typed, dyn, execution, input, action, namespace, name)
	default:
		return nil, invalid("unsupported gateway resource kind %q", resourceKind)
	}
}

func gatewayResource(ctx context.Context, typed kubernetes.Interface, dyn dynamic.Interface, execution ExecutionContext, input LifecycleInput, action, namespace, name string) (map[string]string, error) {
	gvr := gatewayGVR
	switch strings.TrimSpace(action) {
	case "apply":
		obj, err := desiredGateway(execution, input, namespace, name)
		if err != nil {
			return nil, err
		}
		if err := validateGatewayClass(ctx, dyn, obj); err != nil {
			return nil, err
		}
		if err := validateGatewayCertificates(ctx, typed, namespace, obj); err != nil {
			return nil, err
		}
		return applyManagedResource(ctx, dyn, gvr, obj, namespace, name, "gateway")
	case "delete":
		return deleteManagedResource(ctx, dyn, gvr, namespace, name, input, "gateway")
	case "rollback":
		return rollbackManagedResource(ctx, dyn, gvr, namespace, name, input, "gateway")
	default:
		return nil, invalid("unsupported gateway action %q", action)
	}
}

func httpRouteResource(ctx context.Context, typed kubernetes.Interface, dyn dynamic.Interface, execution ExecutionContext, input LifecycleInput, action, namespace, name string) (map[string]string, error) {
	gvr := httpRouteGVR
	switch strings.TrimSpace(action) {
	case "apply":
		obj, err := desiredHTTPRoute(execution, input, namespace, name)
		if err != nil {
			return nil, err
		}
		if err := validateHTTPRouteRefs(ctx, typed, dyn, namespace, obj); err != nil {
			return nil, err
		}
		return applyManagedResource(ctx, dyn, gvr, obj, namespace, name, "httproute")
	case "delete":
		return deleteManagedResource(ctx, dyn, gvr, namespace, name, input, "httproute")
	case "rollback":
		return rollbackManagedResource(ctx, dyn, gvr, namespace, name, input, "httproute")
	default:
		return nil, invalid("unsupported httproute action %q", action)
	}
}

func desiredGateway(execution ExecutionContext, input LifecycleInput, namespace, name string) (*unstructured.Unstructured, error) {
	className, _ := input.Parameters["gatewayClassName"].(string)
	if strings.TrimSpace(className) == "" || len(className) > 253 {
		return nil, invalid("gatewayClassName is required")
	}
	rawListeners, ok := input.Parameters["listeners"].([]any)
	if !ok || len(rawListeners) == 0 || len(rawListeners) > 8 {
		return nil, invalid("listeners must contain 1 to 8 entries")
	}
	listeners := make([]any, 0, len(rawListeners))
	for _, raw := range rawListeners {
		listener, ok := raw.(map[string]any)
		if !ok {
			return nil, invalid("gateway listener must be an object")
		}
		entry, err := gatewayListener(listener)
		if err != nil {
			return nil, err
		}
		listeners = append(listeners, entry)
	}
	description, _ := input.Parameters["description"].(string)
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "gateway.networking.k8s.io/v1",
		"kind":       "Gateway",
		"metadata": map[string]any{
			"name":      name,
			"namespace": namespace,
			"annotations": map[string]any{
				"hnb.io/description": description,
			},
		},
		"spec": map[string]any{
			"gatewayClassName": className,
			"listeners":        listeners,
		},
	}}
	obj.SetLabels(map[string]string{"hnb.io/managed-by": gatewayManagedBy})
	_ = execution
	return obj, nil
}

func gatewayListener(listener map[string]any) (map[string]any, error) {
	name, _ := listener["name"].(string)
	protocol, _ := listener["protocol"].(string)
	if strings.TrimSpace(name) == "" || len(name) > 253 {
		return nil, invalid("gateway listener name is required")
	}
	port, ok := numericParameter(listener["port"])
	if !ok || port < 1 || port > 65535 {
		return nil, invalid("gateway listener port must be between 1 and 65535")
	}
	if protocol != "HTTP" && protocol != "HTTPS" {
		return nil, invalid("gateway listener protocol must be HTTP or HTTPS")
	}
	entry := map[string]any{"name": name, "port": int64(port), "protocol": protocol}
	if hostname, ok := listener["hostname"].(string); ok && strings.TrimSpace(hostname) != "" {
		if len(hostname) > 253 {
			return nil, invalid("gateway listener hostname is too long")
		}
		entry["hostname"] = hostname
	}
	certRefs, _ := listener["certificateRefs"].([]any)
	if protocol == "HTTPS" {
		if len(certRefs) == 0 || len(certRefs) > 1 {
			return nil, invalid("HTTPS listener requires exactly one certificateRef")
		}
	} else if len(certRefs) > 0 {
		return nil, invalid("certificateRef is only supported on HTTPS listeners")
	}
	if len(certRefs) == 1 {
		ref, ok := certRefs[0].(map[string]any)
		if !ok {
			return nil, invalid("certificateRef must be an object")
		}
		secretName, _ := ref["name"].(string)
		if strings.TrimSpace(secretName) == "" || len(secretName) > 253 {
			return nil, invalid("certificateRef name is required")
		}
		if refNamespace, _ := ref["namespace"].(string); refNamespace != "" {
			return nil, invalid("cross-namespace certificateRef is not supported")
		}
		entry["tls"] = map[string]any{"certificateRefs": []any{map[string]any{"name": secretName}}}
	}
	return entry, nil
}

func validateGatewayClass(ctx context.Context, dyn dynamic.Interface, obj *unstructured.Unstructured) error {
	className, _, _ := unstructured.NestedString(obj.Object, "spec", "gatewayClassName")
	class, err := dyn.Resource(gatewayClassGVR).Get(ctx, className, metav1.GetOptions{})
	if err != nil {
		return targetError("get gateway class", err)
	}
	conditions, _, _ := unstructured.NestedSlice(class.Object, "status", "conditions")
	for _, raw := range conditions {
		condition, _ := raw.(map[string]any)
		if condition["type"] == "Accepted" && condition["status"] == "True" {
			return nil
		}
	}
	return fail(409, ErrorResourceConflict, false, "gateway class %q is not accepted", className)
}

func validateGatewayCertificates(ctx context.Context, client kubernetes.Interface, namespace string, obj *unstructured.Unstructured) error {
	listeners, _, _ := unstructured.NestedSlice(obj.Object, "spec", "listeners")
	for _, raw := range listeners {
		listener, _ := raw.(map[string]any)
		tlsConfig, _ := listener["tls"].(map[string]any)
		refs, _ := tlsConfig["certificateRefs"].([]any)
		for _, rawRef := range refs {
			ref, _ := rawRef.(map[string]any)
			name, _ := ref["name"].(string)
			secret, err := client.CoreV1().Secrets(namespace).Get(ctx, name, metav1.GetOptions{})
			if err != nil {
				return targetError("get gateway certificate", err)
			}
			if err := validateTLSSecret(secret); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateTLSSecret(secret *corev1.Secret) error {
	if secret.Type != corev1.SecretTypeTLS {
		return fail(409, ErrorResourceConflict, false, "certificate secret %q must be type kubernetes.io/tls", secret.Name)
	}
	certPEM, keyPEM := secret.Data[corev1.TLSCertKey], secret.Data[corev1.TLSPrivateKeyKey]
	if len(certPEM) == 0 || len(keyPEM) == 0 {
		return fail(409, ErrorResourceConflict, false, "certificate secret %q must contain tls.crt and tls.key", secret.Name)
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return fail(409, ErrorResourceConflict, false, "certificate secret %q contains an invalid key pair", secret.Name)
	}
	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return fail(409, ErrorResourceConflict, false, "certificate secret %q contains an invalid certificate", secret.Name)
	}
	now := time.Now()
	if now.Before(cert.NotBefore) || now.After(cert.NotAfter) {
		return fail(409, ErrorResourceConflict, false, "certificate secret %q is expired or not yet valid", secret.Name)
	}
	return nil
}

func desiredHTTPRoute(execution ExecutionContext, input LifecycleInput, namespace, name string) (*unstructured.Unstructured, error) {
	parents, ok := input.Parameters["parentRefs"].([]any)
	if !ok || len(parents) == 0 || len(parents) > 4 {
		return nil, invalid("parentRefs must contain 1 to 4 entries")
	}
	parentRefs := make([]any, 0, len(parents))
	for _, raw := range parents {
		parent, ok := raw.(map[string]any)
		if !ok {
			return nil, invalid("parentRef must be an object")
		}
		gatewayName, _ := parent["name"].(string)
		if strings.TrimSpace(gatewayName) == "" || len(gatewayName) > 253 {
			return nil, invalid("parentRef gateway name is required")
		}
		entry := map[string]any{"group": "gateway.networking.k8s.io", "kind": "Gateway", "name": gatewayName}
		if ns, _ := parent["namespace"].(string); ns != "" && ns != namespace {
			return nil, invalid("cross-namespace parentRef is not supported")
		}
		if section, _ := parent["sectionName"].(string); section != "" {
			if len(section) > 253 {
				return nil, invalid("parentRef sectionName is too long")
			}
			entry["sectionName"] = section
		}
		parentRefs = append(parentRefs, entry)
	}
	hostnames := []any{}
	if rawHosts, ok := input.Parameters["hostnames"].([]any); ok {
		if len(rawHosts) > 8 {
			return nil, invalid("hostnames contains too many entries")
		}
		for _, raw := range rawHosts {
			host, ok := raw.(string)
			if !ok || strings.TrimSpace(host) == "" || len(host) > 253 {
				return nil, invalid("hostname is invalid")
			}
			hostnames = append(hostnames, host)
		}
	}
	rawRules, ok := input.Parameters["rules"].([]any)
	if !ok || len(rawRules) == 0 || len(rawRules) > 16 {
		return nil, invalid("rules must contain 1 to 16 entries")
	}
	rules := make([]any, 0, len(rawRules))
	for _, raw := range rawRules {
		rule, ok := raw.(map[string]any)
		if !ok {
			return nil, invalid("httproute rule must be an object")
		}
		matches := []any{}
		if path, _ := rule["path"].(string); path != "" {
			pathType, _ := rule["pathType"].(string)
			if pathType == "" {
				pathType = "PathPrefix"
			}
			if pathType != "PathPrefix" && pathType != "Exact" {
				return nil, invalid("httproute pathType must be PathPrefix or Exact")
			}
			matches = append(matches, map[string]any{"path": map[string]any{"type": pathType, "value": path}})
		}
		rawBackends, ok := rule["backendRefs"].([]any)
		if !ok || len(rawBackends) == 0 || len(rawBackends) > 8 {
			return nil, invalid("httproute rule backendRefs must contain 1 to 8 entries")
		}
		backends := make([]any, 0, len(rawBackends))
		for _, rawBackend := range rawBackends {
			backend, ok := rawBackend.(map[string]any)
			if !ok {
				return nil, invalid("httproute backendRef must be an object")
			}
			serviceName, _ := backend["name"].(string)
			if strings.TrimSpace(serviceName) == "" || len(serviceName) > 253 {
				return nil, invalid("httproute backend service name is required")
			}
			ns, _ := backend["namespace"].(string)
			if ns != "" && ns != namespace {
				if issues := validation.IsDNS1123Label(ns); len(issues) != 0 {
					return nil, invalid("httproute backend namespace is invalid")
				}
			}
			port, ok := numericParameter(backend["port"])
			if !ok || port < 1 || port > 65535 {
				return nil, invalid("httproute backend port must be between 1 and 65535")
			}
			entry := map[string]any{"name": serviceName, "port": int64(port)}
			if ns != "" && ns != namespace {
				entry["namespace"] = ns
			}
			if weight, ok := numericParameter(backend["weight"]); ok {
				if weight < 0 || weight > 1_000_000 {
					return nil, invalid("httproute backend weight is invalid")
				}
				entry["weight"] = int64(weight)
			}
			backends = append(backends, entry)
		}
		rules = append(rules, map[string]any{"matches": matches, "backendRefs": backends})
	}
	description, _ := input.Parameters["description"].(string)
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "gateway.networking.k8s.io/v1",
		"kind":       "HTTPRoute",
		"metadata": map[string]any{
			"name":      name,
			"namespace": namespace,
			"annotations": map[string]any{
				"hnb.io/description": description,
			},
		},
		"spec": map[string]any{
			"parentRefs": parentRefs,
			"hostnames":  hostnames,
			"rules":      rules,
		},
	}}
	obj.SetLabels(map[string]string{"hnb.io/managed-by": gatewayManagedBy})
	_ = execution
	return obj, nil
}

func validateHTTPRouteRefs(ctx context.Context, typed kubernetes.Interface, dyn dynamic.Interface, namespace string, obj *unstructured.Unstructured) error {
	parents, _, _ := unstructured.NestedSlice(obj.Object, "spec", "parentRefs")
	for _, raw := range parents {
		parent, _ := raw.(map[string]any)
		name, _ := parent["name"].(string)
		gateways, err := dyn.Resource(gatewayGVR).Namespace(namespace).List(ctx, metav1.ListOptions{})
		if err != nil {
			return targetError("list parent gateways", err)
		}
		var gateway *unstructured.Unstructured
		for index := range gateways.Items {
			if gateways.Items[index].GetName() == name {
				gateway = &gateways.Items[index]
				break
			}
		}
		if gateway == nil {
			return fail(409, ErrorResourceConflict, false, "parent gateway %q does not exist", name)
		}
		section, _ := parent["sectionName"].(string)
		if section != "" {
			listeners, _, _ := unstructured.NestedSlice(gateway.Object, "spec", "listeners")
			found := false
			for _, rawListener := range listeners {
				listener, _ := rawListener.(map[string]any)
				if listener["name"] == section {
					found = true
					break
				}
			}
			if !found {
				return fail(409, ErrorResourceConflict, false, "parent gateway listener %q does not exist", section)
			}
		}
	}
	rules, _, _ := unstructured.NestedSlice(obj.Object, "spec", "rules")
	for _, raw := range rules {
		rule, _ := raw.(map[string]any)
		backends, _ := rule["backendRefs"].([]any)
		for _, rawBackend := range backends {
			backend, _ := rawBackend.(map[string]any)
			name, _ := backend["name"].(string)
			backendNamespace, _ := backend["namespace"].(string)
			if backendNamespace == "" {
				backendNamespace = namespace
			}
			if backendNamespace != namespace {
				if err := validateReferenceGrant(ctx, dyn, namespace, backendNamespace, name); err != nil {
					return err
				}
			}
			service, err := typed.CoreV1().Services(backendNamespace).Get(ctx, name, metav1.GetOptions{})
			if err != nil {
				return targetError("get httproute backend service", err)
			}
			port, _ := numericParameter(backend["port"])
			if !serviceHasPort(service, int32(port)) {
				return fail(409, ErrorResourceConflict, false, "backend service %q does not expose port %d", backendNamespace+"/"+name, int64(port))
			}
		}
	}
	return nil
}

func validateReferenceGrant(ctx context.Context, dyn dynamic.Interface, fromNamespace, toNamespace, serviceName string) error {
	grants, err := dyn.Resource(referenceGrantGVR).Namespace(toNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return targetError("list ReferenceGrants", err)
	}
	for _, grant := range grants.Items {
		from, _, _ := unstructured.NestedSlice(grant.Object, "spec", "from")
		to, _, _ := unstructured.NestedSlice(grant.Object, "spec", "to")
		if referenceGrantAllows(from, to, fromNamespace, serviceName) {
			return nil
		}
	}
	return fail(409, ErrorResourceConflict, false, "cross-namespace backend %s/%s requires a ReferenceGrant from %s", toNamespace, serviceName, fromNamespace)
}

func referenceGrantAllows(from, to []any, fromNamespace, serviceName string) bool {
	matchedFrom := false
	for _, raw := range from {
		entry, _ := raw.(map[string]any)
		if entry["group"] != "gateway.networking.k8s.io" || entry["kind"] != "HTTPRoute" || entry["namespace"] != fromNamespace {
			continue
		}
		matchedFrom = true
		break
	}
	if !matchedFrom {
		return false
	}
	for _, raw := range to {
		entry, _ := raw.(map[string]any)
		group, _ := entry["group"].(string)
		name, _ := entry["name"].(string)
		if group == "" && entry["kind"] == "Service" && entry["namespace"] == nil && (name == "" || name == serviceName) {
			return true
		}
	}
	return false
}

func serviceHasPort(service *corev1.Service, port int32) bool {
	for _, candidate := range service.Spec.Ports {
		if candidate.Port == port {
			return true
		}
	}
	return false
}

func applyManagedResource(ctx context.Context, dyn dynamic.Interface, gvr schema.GroupVersionResource, desired *unstructured.Unstructured, namespace, name, kind string) (map[string]string, error) {
	existing, err := dyn.Resource(gvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if !apierrors.IsNotFound(err) {
			return nil, targetError("get "+kind, err)
		}
		created, err := dyn.Resource(gvr).Namespace(namespace).Create(ctx, desired, metav1.CreateOptions{})
		if err != nil {
			return nil, targetError("create "+kind, err)
		}
		return map[string]string{"action": kind + ".created", "namespace": namespace, "name": name, "uid": string(created.GetUID())}, nil
	}
	if existing.GetLabels()["hnb.io/managed-by"] != gatewayManagedBy {
		return nil, fail(409, ErrorResourceConflict, false, "%s is not owned by the gateway provider", kind)
	}
	previous, err := json.Marshal(existing.Object)
	if err != nil {
		return nil, fail(500, ErrorInvalidRequest, false, "encode previous %s", kind)
	}
	annotations := map[string]string{}
	for key, value := range existing.GetAnnotations() {
		annotations[key] = value
	}
	for key, value := range desired.GetAnnotations() {
		annotations[key] = value
	}
	annotations[gatewayPreviousSpec] = base64.StdEncoding.EncodeToString(previous)
	annotations[gatewayPreviousDesc] = existing.GetAnnotations()["hnb.io/description"]
	desired.SetAnnotations(annotations)
	labels := map[string]string{}
	for key, value := range existing.GetLabels() {
		labels[key] = value
	}
	for key, value := range desired.GetLabels() {
		labels[key] = value
	}
	labels["hnb.io/managed-by"] = gatewayManagedBy
	desired.SetLabels(labels)
	desired.SetResourceVersion(existing.GetResourceVersion())
	desired.SetUID(existing.GetUID())
	updated, err := dyn.Resource(gvr).Namespace(namespace).Update(ctx, desired, metav1.UpdateOptions{})
	if err != nil {
		return nil, targetError("update "+kind, err)
	}
	return map[string]string{"action": kind + ".updated", "namespace": namespace, "name": name, "uid": string(updated.GetUID())}, nil
}

func deleteManagedResource(ctx context.Context, dyn dynamic.Interface, gvr schema.GroupVersionResource, namespace, name string, input LifecycleInput, kind string) (map[string]string, error) {
	expectedUID, _ := input.Parameters["expectedUID"].(string)
	if strings.TrimSpace(expectedUID) == "" {
		return nil, invalid("expectedUID is required")
	}
	existing, err := dyn.Resource(gvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get "+kind, err)
	}
	if existing.GetLabels()["hnb.io/managed-by"] != gatewayManagedBy {
		return nil, fail(409, ErrorResourceConflict, false, "%s is not owned by the gateway provider", kind)
	}
	if string(existing.GetUID()) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "%s UID does not match expected UID", kind)
	}
	if err := dyn.Resource(gvr).Namespace(namespace).Delete(ctx, name, metav1.DeleteOptions{}); err != nil {
		return nil, targetError("delete "+kind, err)
	}
	return map[string]string{"action": kind + ".deleted", "namespace": namespace, "name": name, "uid": expectedUID}, nil
}

func rollbackManagedResource(ctx context.Context, dyn dynamic.Interface, gvr schema.GroupVersionResource, namespace, name string, input LifecycleInput, kind string) (map[string]string, error) {
	expectedUID, _ := input.Parameters["expectedUID"].(string)
	if strings.TrimSpace(expectedUID) == "" {
		return nil, invalid("expectedUID is required")
	}
	existing, err := dyn.Resource(gvr).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, targetError("get "+kind, err)
	}
	if existing.GetLabels()["hnb.io/managed-by"] != gatewayManagedBy {
		return nil, fail(409, ErrorResourceConflict, false, "%s is not owned by the gateway provider", kind)
	}
	if string(existing.GetUID()) != expectedUID {
		return nil, fail(409, ErrorResourceConflict, false, "%s UID does not match expected UID", kind)
	}
	encoded := existing.GetAnnotations()[gatewayPreviousSpec]
	if encoded == "" {
		return nil, fail(409, ErrorResourceConflict, false, "%s has no previous revision", kind)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fail(500, ErrorInvalidRequest, false, "decode previous %s", kind)
	}
	var previous map[string]any
	if err := json.Unmarshal(raw, &previous); err != nil {
		return nil, fail(500, ErrorInvalidRequest, false, "parse previous %s", kind)
	}
	spec, ok := previous["spec"].(map[string]any)
	if !ok {
		return nil, fail(500, ErrorInvalidRequest, false, "previous "+"%s has no spec", kind)
	}
	existing.Object["spec"] = spec
	annotations := existing.GetAnnotations()
	delete(annotations, gatewayPreviousSpec)
	if desc := annotations[gatewayPreviousDesc]; desc != "" {
		annotations["hnb.io/description"] = desc
	}
	delete(annotations, gatewayPreviousDesc)
	existing.SetAnnotations(annotations)
	updated, err := dyn.Resource(gvr).Namespace(namespace).Update(ctx, existing, metav1.UpdateOptions{})
	if err != nil {
		return nil, targetError("rollback "+kind, err)
	}
	return map[string]string{"action": kind + ".rolled-back", "namespace": namespace, "name": name, "uid": string(updated.GetUID())}, nil
}
