package handler

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type networkGatewayClass struct {
	Name           string `json:"name"`
	ControllerName string `json:"controllerName"`
	Accepted       bool   `json:"accepted"`
	AcceptedReason string `json:"acceptedReason,omitempty"`
}

type networkGatewayCertificate struct {
	Secret      string   `json:"secret"`
	Status      string   `json:"status"`
	Reason      string   `json:"reason,omitempty"`
	Subject     string   `json:"subject,omitempty"`
	Issuer      string   `json:"issuer,omitempty"`
	TrustStatus string   `json:"trustStatus,omitempty"`
	DNSNames    []string `json:"dnsNames"`
	NotBefore   string   `json:"notBefore,omitempty"`
	NotAfter    string   `json:"notAfter,omitempty"`
}

type networkGatewayListener struct {
	Name              string                     `json:"name"`
	Port              int                        `json:"port"`
	Protocol          string                     `json:"protocol"`
	Hostname          string                     `json:"hostname,omitempty"`
	CertificateSecret string                     `json:"certificateSecret,omitempty"`
	Certificate       *networkGatewayCertificate `json:"certificate,omitempty"`
}

type networkGateway struct {
	Name              string                   `json:"name"`
	Namespace         string                   `json:"namespace"`
	GatewayClassName  string                   `json:"gatewayClassName"`
	Programmed        bool                     `json:"programmed"`
	ProgrammedReason  string                   `json:"programmedReason,omitempty"`
	Addresses         []string                 `json:"addresses"`
	UID               string                   `json:"uid"`
	Managed           bool                     `json:"managed"`
	RollbackAvailable bool                     `json:"rollbackAvailable"`
	Listeners         []networkGatewayListener `json:"listeners"`
}

type networkHTTPRoute struct {
	Name              string   `json:"name"`
	Namespace         string   `json:"namespace"`
	Hostnames         []string `json:"hostnames"`
	ParentRefs        []string `json:"parentRefs"`
	BackendRefs       []string `json:"backendRefs"`
	Accepted          bool     `json:"accepted"`
	ResolvedRefs      bool     `json:"resolvedRefs"`
	UID               string   `json:"uid"`
	Managed           bool     `json:"managed"`
	RollbackAvailable bool     `json:"rollbackAvailable"`
}

type networkPolicySummary struct {
	Name         string            `json:"name"`
	Namespace    string            `json:"namespace"`
	PodSelector  map[string]string `json:"podSelector"`
	PolicyTypes  []string          `json:"policyTypes"`
	IngressRules int               `json:"ingressRules"`
	EgressRules  int               `json:"egressRules"`
	Managed      bool              `json:"managed"`
	CreatedAt    string            `json:"createdAt,omitempty"`
}

type networkDiagnostic struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Resource string `json:"resource,omitempty"`
	Message  string `json:"message"`
}

type networkGatewaySection struct {
	Available      bool                  `json:"available"`
	Error          string                `json:"error,omitempty"`
	GatewayClasses []networkGatewayClass `json:"gatewayClasses"`
	Gateways       []networkGateway      `json:"gateways"`
	HTTPRoutes     []networkHTTPRoute    `json:"httpRoutes"`
}

type networkPolicySection struct {
	Available bool                   `json:"available"`
	Error     string                 `json:"error,omitempty"`
	Items     []networkPolicySummary `json:"items"`
}

type networkClusterwidePolicy struct {
	Name             string            `json:"name"`
	UID              string            `json:"uid"`
	Managed          bool              `json:"managed"`
	EndpointSelector map[string]string `json:"endpointSelector"`
	IngressRules     int               `json:"ingressRules"`
	EgressRules      int               `json:"egressRules"`
	CreatedAt        string            `json:"createdAt,omitempty"`
}

type networkClusterwidePolicySection struct {
	Available bool                       `json:"available"`
	Error     string                     `json:"error,omitempty"`
	Items     []networkClusterwidePolicy `json:"items"`
}

type networkInventory struct {
	ClusterID           string                          `json:"clusterId"`
	ObservedAt          string                          `json:"observedAt"`
	GatewayAPI          networkGatewaySection           `json:"gatewayApi"`
	NetworkPolicies     networkPolicySection            `json:"networkPolicies"`
	ClusterwidePolicies networkClusterwidePolicySection `json:"clusterwidePolicies"`
	Diagnostics         []networkDiagnostic             `json:"diagnostics"`
}

type clusterResourceResult struct {
	Body       []byte
	StatusCode int
	Err        string
}

// NetworkInventory exposes a read-only, live inventory of Gateway API and
// NetworkPolicy objects. It is intentionally not a lifecycle endpoint: create,
// update and rollback must go through a provider-backed Operation.
func (h *ProxyHandler) NetworkInventory(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	gatewayClasses := h.fetchClusterResource(r, clusterID, "apis/gateway.networking.k8s.io/v1/gatewayclasses")
	gateways := h.fetchClusterResource(r, clusterID, "apis/gateway.networking.k8s.io/v1/gateways")
	routes := h.fetchClusterResource(r, clusterID, "apis/gateway.networking.k8s.io/v1/httproutes")
	policies := h.fetchClusterResource(r, clusterID, "apis/networking.k8s.io/v1/networkpolicies")
	inventory := buildNetworkInventory(clusterID, gatewayClasses, gateways, routes, policies)
	clusterwide := h.fetchClusterResource(r, clusterID, "apis/cilium.io/v2/ciliumclusterwidecnetworkpolicies")
	if clusterwide.Err != "" {
		inventory.ClusterwidePolicies.Error = clusterwide.Err
		inventory.Diagnostics = append(inventory.Diagnostics, networkDiagnostic{Code: "CLUSTERWIDE_POLICY_UNAVAILABLE", Severity: "warning", Message: clusterwide.Err})
	} else {
		inventory.ClusterwidePolicies.Available = true
		inventory.ClusterwidePolicies.Items = mapClusterwidePolicies(clusterwide.Body)
	}
	h.enrichCertificateDiagnostics(r, clusterID, &inventory)
	h.enrichRouteDiagnostics(r, clusterID, &inventory)
	enrichDNSDiagnostics(&inventory)
	writeJSONResponse(w, inventory)
}

func writeJSONResponse(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": "success", "data": value})
}

func (h *ProxyHandler) fetchClusterResource(r *http.Request, clusterID, path string) clusterResourceResult {
	payload := proxyRequestPayload(r, path, map[string]string{"Accept": "application/json"}, nil)
	resp, err := h.tunnelServer.ProxyRequest(clusterID, payload)
	if err != nil {
		remote, remoteErr := h.proxyRemote(clusterID, payload)
		if remoteErr != nil {
			return clusterResourceResult{Err: fmt.Sprintf("proxy unavailable: %v", remoteErr)}
		}
		resp = remote
	}
	result := clusterResourceResult{Body: resp.Body, StatusCode: resp.StatusCode}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		result.Err = fmt.Sprintf("target returned HTTP %d", resp.StatusCode)
	}
	return result
}

func buildNetworkInventory(clusterID string, gatewayClasses, gateways, routes, policies clusterResourceResult) networkInventory {
	inventory := networkInventory{
		ClusterID: clusterID, ObservedAt: time.Now().UTC().Format(time.RFC3339),
		GatewayAPI:          networkGatewaySection{GatewayClasses: []networkGatewayClass{}, Gateways: []networkGateway{}, HTTPRoutes: []networkHTTPRoute{}},
		NetworkPolicies:     networkPolicySection{Items: []networkPolicySummary{}},
		ClusterwidePolicies: networkClusterwidePolicySection{Items: []networkClusterwidePolicy{}},
		Diagnostics:         []networkDiagnostic{},
	}
	if gatewayClasses.Err != "" || gateways.Err != "" || routes.Err != "" {
		inventory.GatewayAPI.Error = firstNonEmpty(gatewayClasses.Err, gateways.Err, routes.Err)
		inventory.Diagnostics = append(inventory.Diagnostics, networkDiagnostic{Code: "GATEWAY_API_UNAVAILABLE", Severity: "blocked", Message: inventory.GatewayAPI.Error})
	} else {
		inventory.GatewayAPI.Available = true
		inventory.GatewayAPI.GatewayClasses = mapGatewayClasses(gatewayClasses.Body)
		inventory.GatewayAPI.Gateways = mapGateways(gateways.Body)
		inventory.GatewayAPI.HTTPRoutes = mapHTTPRoutes(routes.Body)
	}
	if policies.Err != "" {
		inventory.NetworkPolicies.Error = policies.Err
		inventory.Diagnostics = append(inventory.Diagnostics, networkDiagnostic{Code: "NETWORK_POLICY_UNAVAILABLE", Severity: "blocked", Message: policies.Err})
	} else {
		inventory.NetworkPolicies.Available = true
		inventory.NetworkPolicies.Items = mapNetworkPolicies(policies.Body)
	}
	inventory.Diagnostics = append(inventory.Diagnostics, networkDiagnostics(inventory)...)
	return inventory
}

func mapGatewayClasses(body []byte) []networkGatewayClass {
	items := mapK8sItems(body)
	result := make([]networkGatewayClass, 0, len(items))
	for _, item := range items {
		metadata := mapObject(item["metadata"])
		status, reason := k8sCondition(item, "Accepted")
		result = append(result, networkGatewayClass{
			Name: stringValue(metadata["name"]), ControllerName: stringValue(mapObject(item["spec"])["controllerName"]),
			Accepted: status == "True", AcceptedReason: reason,
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

func mapGateways(body []byte) []networkGateway {
	items := mapK8sItems(body)
	result := make([]networkGateway, 0, len(items))
	for _, item := range items {
		metadata := mapObject(item["metadata"])
		spec := mapObject(item["spec"])
		programmed, reason := k8sCondition(item, "Programmed")
		addresses := []string{}
		for _, raw := range arrayValue(mapObject(item["status"])["addresses"]) {
			address := mapObject(raw)
			if value := stringValue(address["value"]); value != "" {
				addresses = append(addresses, value)
			} else if value := stringValue(address["address"]); value != "" {
				addresses = append(addresses, value)
			}
		}
		result = append(result, networkGateway{
			Name: stringValue(metadata["name"]), Namespace: stringValue(metadata["namespace"]),
			GatewayClassName: stringValue(spec["gatewayClassName"]), Programmed: programmed == "True",
			ProgrammedReason: reason, Addresses: addresses,
			UID: stringValue(metadata["uid"]), Managed: stringValue(mapObject(metadata["labels"])["hnb.io/managed-by"]) == "hnb-gateway",
			RollbackAvailable: stringValue(mapObject(metadata["annotations"])["hnb.io/previous-spec"]) != "",
			Listeners:         mapGatewayListeners(spec),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Namespace+"/"+result[i].Name < result[j].Namespace+"/"+result[j].Name
	})
	return result
}

func mapHTTPRoutes(body []byte) []networkHTTPRoute {
	items := mapK8sItems(body)
	result := make([]networkHTTPRoute, 0, len(items))
	for _, item := range items {
		metadata := mapObject(item["metadata"])
		spec := mapObject(item["spec"])
		accepted, _ := k8sCondition(item, "Accepted")
		resolved, _ := k8sCondition(item, "ResolvedRefs")
		parents := []string{}
		for _, raw := range arrayValue(spec["parentRefs"]) {
			parent := mapObject(raw)
			name := stringValue(parent["name"])
			if name == "" {
				continue
			}
			ns := stringValue(parent["namespace"])
			if ns == "" {
				ns = stringValue(metadata["namespace"])
			}
			parents = append(parents, ns+"/"+name)
		}
		backends := []string{}
		for _, raw := range arrayValue(spec["rules"]) {
			for _, backendRaw := range arrayValue(mapObject(raw)["backendRefs"]) {
				backend := mapObject(backendRaw)
				name := stringValue(backend["name"])
				if name == "" {
					continue
				}
				if namespace := stringValue(backend["namespace"]); namespace != "" && namespace != stringValue(metadata["namespace"]) {
					name = namespace + "/" + name
				}
				port := stringValue(backend["port"])
				if port != "" {
					name += ":" + port
				}
				backends = append(backends, name)
			}
		}
		result = append(result, networkHTTPRoute{
			Name: stringValue(metadata["name"]), Namespace: stringValue(metadata["namespace"]),
			Hostnames: stringArray(spec["hostnames"]), ParentRefs: parents, BackendRefs: backends,
			Accepted: accepted == "True", ResolvedRefs: resolved == "True",
			UID: stringValue(metadata["uid"]), Managed: stringValue(mapObject(metadata["labels"])["hnb.io/managed-by"]) == "hnb-gateway",
			RollbackAvailable: stringValue(mapObject(metadata["annotations"])["hnb.io/previous-spec"]) != "",
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Namespace+"/"+result[i].Name < result[j].Namespace+"/"+result[j].Name
	})
	return result
}

func mapClusterwidePolicies(body []byte) []networkClusterwidePolicy {
	items := mapK8sItems(body)
	result := make([]networkClusterwidePolicy, 0, len(items))
	for _, item := range items {
		metadata := mapObject(item["metadata"])
		spec := mapObject(item["spec"])
		annotations := mapObject(metadata["annotations"])
		result = append(result, networkClusterwidePolicy{
			Name: stringValue(metadata["name"]), UID: stringValue(metadata["uid"]),
			Managed:          stringValue(annotations["hnb.io/managed-by"]) != "",
			EndpointSelector: stringMapValue(mapObject(spec["endpointSelector"])["matchLabels"]),
			IngressRules:     len(arrayValue(spec["ingress"])), EgressRules: len(arrayValue(spec["egress"])),
			CreatedAt: stringValue(metadata["creationTimestamp"]),
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

func mapNetworkPolicies(body []byte) []networkPolicySummary {
	items := mapK8sItems(body)
	result := make([]networkPolicySummary, 0, len(items))
	for _, item := range items {
		metadata := mapObject(item["metadata"])
		spec := mapObject(item["spec"])
		labels := mapObject(metadata["labels"])
		result = append(result, networkPolicySummary{
			Name: stringValue(metadata["name"]), Namespace: stringValue(metadata["namespace"]),
			PodSelector: stringMapValue(mapObject(spec["podSelector"])["matchLabels"]),
			PolicyTypes: stringArray(spec["policyTypes"]), IngressRules: len(arrayValue(spec["ingress"])),
			EgressRules: len(arrayValue(spec["egress"])), Managed: stringValue(labels["hnb.io/managed-by"]) != "",
			CreatedAt: stringValue(metadata["creationTimestamp"]),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Namespace+"/"+result[i].Name < result[j].Namespace+"/"+result[j].Name
	})
	return result
}

func networkDiagnostics(inventory networkInventory) []networkDiagnostic {
	result := []networkDiagnostic{}
	if inventory.GatewayAPI.Available {
		accepted := false
		for _, class := range inventory.GatewayAPI.GatewayClasses {
			if class.Accepted {
				accepted = true
				break
			}
		}
		if !accepted {
			result = append(result, networkDiagnostic{Code: "GATEWAY_CLASS_NOT_ACCEPTED", Severity: "warning", Message: "No GatewayClass has Accepted=True."})
		}
		for _, gateway := range inventory.GatewayAPI.Gateways {
			if !gateway.Programmed {
				result = append(result, networkDiagnostic{Code: "GATEWAY_NOT_PROGRAMMED", Severity: "warning", Resource: gateway.Namespace + "/" + gateway.Name, Message: "Gateway is not Programmed=True."})
			}
		}
		for _, route := range inventory.GatewayAPI.HTTPRoutes {
			if !route.Accepted || !route.ResolvedRefs {
				result = append(result, networkDiagnostic{Code: "HTTPROUTE_NOT_READY", Severity: "warning", Resource: route.Namespace + "/" + route.Name, Message: "HTTPRoute is not Accepted and ResolvedRefs."})
			}
		}
	}
	if inventory.NetworkPolicies.Available && len(inventory.NetworkPolicies.Items) == 0 {
		result = append(result, networkDiagnostic{Code: "NO_NETWORK_POLICY", Severity: "info", Message: "No NetworkPolicy objects were observed in the target."})
	}
	return result
}

var lookupHostname = func(ctx context.Context, host string) ([]string, error) {
	return net.DefaultResolver.LookupHost(ctx, host)
}

func enrichDNSDiagnostics(inventory *networkInventory) {
	if !inventory.GatewayAPI.Available {
		return
	}
	checked := 0
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, gateway := range inventory.GatewayAPI.Gateways {
		for _, listener := range gateway.Listeners {
			hostname := strings.TrimSpace(listener.Hostname)
			if checked >= 20 || hostname == "" || strings.Contains(hostname, "*") {
				continue
			}
			checked++
			addresses, err := lookupHostname(ctx, hostname)
			if err != nil || len(addresses) == 0 {
				message := "Hostname did not resolve."
				if err != nil {
					message = "Hostname did not resolve: " + err.Error()
				}
				inventory.Diagnostics = append(inventory.Diagnostics, networkDiagnostic{
					Code: "DNS_NOT_RESOLVED", Severity: "warning",
					Resource: gateway.Namespace + "/" + gateway.Name + "/" + listener.Name, Message: message,
				})
			}
		}
	}
	for _, route := range inventory.GatewayAPI.HTTPRoutes {
		for _, hostname := range route.Hostnames {
			hostname = strings.TrimSpace(hostname)
			if checked >= 20 || hostname == "" || strings.Contains(hostname, "*") {
				continue
			}
			checked++
			addresses, err := lookupHostname(ctx, hostname)
			if err != nil || len(addresses) == 0 {
				message := "Hostname did not resolve."
				if err != nil {
					message = "Hostname did not resolve: " + err.Error()
				}
				inventory.Diagnostics = append(inventory.Diagnostics, networkDiagnostic{
					Code: "DNS_NOT_RESOLVED", Severity: "warning",
					Resource: route.Namespace + "/" + route.Name + " -> " + hostname, Message: message,
				})
			}
		}
	}
}

func (h *ProxyHandler) enrichRouteDiagnostics(r *http.Request, clusterID string, inventory *networkInventory) {
	if !inventory.GatewayAPI.Available {
		return
	}
	seen := map[string]bool{}
	checked := 0
	for _, route := range inventory.GatewayAPI.HTTPRoutes {
		for _, backend := range route.BackendRefs {
			if checked >= 100 || seen[route.Namespace+"/"+backend] {
				continue
			}
			seen[route.Namespace+"/"+backend] = true
			checked++
			backendNamespace, name, port := parseBackendRef(route.Namespace, backend)
			resource := route.Namespace + "/" + route.Name + " -> " + backend
			if backendNamespace != route.Namespace {
				grants := h.fetchClusterResource(r, clusterID, "apis/gateway.networking.k8s.io/v1beta1/namespaces/"+backendNamespace+"/referencegrants")
				inventory.Diagnostics = append(inventory.Diagnostics, referenceGrantDiagnostics(grants, route.Namespace, backendNamespace, name, resource)...)
			}
			service := h.fetchClusterResource(r, clusterID, "api/v1/namespaces/"+backendNamespace+"/services/"+name)
			endpoints := h.fetchClusterResource(r, clusterID, "api/v1/namespaces/"+backendNamespace+"/endpoints/"+name)
			inventory.Diagnostics = append(inventory.Diagnostics, backendDiagnostics(service, endpoints, name, port, resource)...)
		}
	}
}

func parseBackendRef(defaultNamespace, backend string) (namespace, name, port string) {
	namespace = defaultNamespace
	name = backend
	if index := strings.LastIndex(name, ":"); index > 0 {
		name, port = name[:index], name[index+1:]
	}
	if index := strings.Index(name, "/"); index > 0 {
		namespace, name = name[:index], name[index+1:]
	}
	return namespace, name, port
}

func referenceGrantDiagnostics(grants clusterResourceResult, fromNamespace, toNamespace, serviceName, resource string) []networkDiagnostic {
	if grants.Err != "" {
		return []networkDiagnostic{{Code: "REFERENCE_GRANT_UNAVAILABLE", Severity: "warning", Resource: resource, Message: "ReferenceGrants could not be read."}}
	}
	if referenceGrantAllows(grants.Body, fromNamespace, serviceName) {
		return nil
	}
	return []networkDiagnostic{{Code: "REFERENCE_GRANT_MISSING", Severity: "blocked", Resource: resource, Message: "Cross-namespace backend requires a ReferenceGrant in " + toNamespace + "."}}
}

func referenceGrantAllows(body []byte, fromNamespace, serviceName string) bool {
	for _, item := range mapK8sItems(body) {
		spec := mapObject(item["spec"])
		fromMatched := false
		for _, raw := range arrayValue(spec["from"]) {
			entry := mapObject(raw)
			if stringValue(entry["group"]) == "gateway.networking.k8s.io" && stringValue(entry["kind"]) == "HTTPRoute" && stringValue(entry["namespace"]) == fromNamespace {
				fromMatched = true
				break
			}
		}
		if !fromMatched {
			continue
		}
		for _, raw := range arrayValue(spec["to"]) {
			entry := mapObject(raw)
			name := stringValue(entry["name"])
			if stringValue(entry["group"]) == "" && stringValue(entry["kind"]) == "Service" && (name == "" || name == serviceName) {
				return true
			}
		}
	}
	return false
}

func backendDiagnostics(service, endpoints clusterResourceResult, name, port, resource string) []networkDiagnostic {
	if service.Err != "" {
		return []networkDiagnostic{{Code: "BACKEND_SERVICE_MISSING", Severity: "blocked", Resource: resource, Message: "Backend Service does not exist."}}
	}
	var payload struct {
		Spec struct {
			Ports []struct {
				Port int `json:"port"`
			} `json:"ports"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(service.Body, &payload); err != nil {
		return []networkDiagnostic{{Code: "BACKEND_SERVICE_INVALID", Severity: "warning", Resource: resource, Message: "Backend Service payload is invalid."}}
	}
	if port != "" {
		found := false
		for _, candidate := range payload.Spec.Ports {
			if strconv.Itoa(candidate.Port) == port {
				found = true
				break
			}
		}
		if !found {
			return []networkDiagnostic{{Code: "BACKEND_PORT_MISSING", Severity: "warning", Resource: resource, Message: "Backend Service does not expose the referenced port."}}
		}
	}
	if endpoints.Err != "" {
		return []networkDiagnostic{{Code: "BACKEND_ENDPOINTS_UNAVAILABLE", Severity: "warning", Resource: resource, Message: "Backend Endpoints could not be read."}}
	}
	if !endpointsHaveAddresses(endpoints.Body) {
		return []networkDiagnostic{{Code: "BACKEND_NO_ENDPOINTS", Severity: "warning", Resource: resource, Message: "Backend Service has no ready endpoint addresses."}}
	}
	return nil
}

func endpointsHaveAddresses(body []byte) bool {
	var payload struct {
		Subsets []struct {
			Addresses []json.RawMessage `json:"addresses"`
		} `json:"subsets"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return false
	}
	for _, subset := range payload.Subsets {
		if len(subset.Addresses) > 0 {
			return true
		}
	}
	return false
}

func mapGatewayListeners(spec map[string]any) []networkGatewayListener {
	raw := arrayValue(spec["listeners"])
	result := make([]networkGatewayListener, 0, len(raw))
	for _, item := range raw {
		listener := mapObject(item)
		entry := networkGatewayListener{
			Name: stringValue(listener["name"]), Port: intValue(listener["port"]),
			Protocol: stringValue(listener["protocol"]), Hostname: stringValue(listener["hostname"]),
		}
		for _, rawRef := range arrayValue(mapObject(listener["tls"])["certificateRefs"]) {
			ref := mapObject(rawRef)
			if name := stringValue(ref["name"]); name != "" {
				entry.CertificateSecret = name
				break
			}
		}
		result = append(result, entry)
	}
	return result
}

func intValue(value any) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case json.Number:
		number, _ := typed.Int64()
		return int(number)
	case int:
		return typed
	default:
		return 0
	}
}

func (h *ProxyHandler) enrichCertificateDiagnostics(r *http.Request, clusterID string, inventory *networkInventory) {
	if !inventory.GatewayAPI.Available {
		return
	}
	for index := range inventory.GatewayAPI.Gateways {
		gateway := &inventory.GatewayAPI.Gateways[index]
		for listenerIndex := range gateway.Listeners {
			listener := &gateway.Listeners[listenerIndex]
			if listener.Protocol != "HTTPS" {
				continue
			}
			if listener.CertificateSecret == "" {
				inventory.Diagnostics = append(inventory.Diagnostics, networkDiagnostic{
					Code: "CERTIFICATE_REFERENCE_MISSING", Severity: "blocked",
					Resource: gateway.Namespace + "/" + gateway.Name + "/" + listener.Name,
					Message:  "HTTPS listener has no certificateRef.",
				})
				continue
			}
			path := "api/v1/namespaces/" + gateway.Namespace + "/secrets/" + listener.CertificateSecret
			secret := h.fetchClusterResource(r, clusterID, path)
			certificate, diagnostics := inspectTLSSecret(secret, listener.CertificateSecret, listener.Hostname, gateway.Namespace+"/"+gateway.Name+"/"+listener.Name)
			listener.Certificate = &certificate
			inventory.Diagnostics = append(inventory.Diagnostics, diagnostics...)
		}
	}
}

func inspectTLSSecret(result clusterResourceResult, secretName, hostname, resource string) (networkGatewayCertificate, []networkDiagnostic) {
	certificate := networkGatewayCertificate{Secret: secretName, Status: "missing", DNSNames: []string{}}
	if result.Err != "" {
		return certificate, []networkDiagnostic{{Code: "CERTIFICATE_UNAVAILABLE", Severity: "blocked", Resource: resource, Message: result.Err}}
	}
	var secret struct {
		Type string            `json:"type"`
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(result.Body, &secret); err != nil {
		certificate.Status = "invalid"
		certificate.Reason = "secret payload is not valid JSON"
		return certificate, []networkDiagnostic{{Code: "CERTIFICATE_INVALID", Severity: "warning", Resource: resource, Message: certificate.Reason}}
	}
	rawCert, _ := base64.StdEncoding.DecodeString(secret.Data["tls.crt"])
	rawKey, _ := base64.StdEncoding.DecodeString(secret.Data["tls.key"])
	pair, err := tls.X509KeyPair(rawCert, rawKey)
	if err != nil {
		certificate.Status = "invalid"
		certificate.Reason = "tls.crt/tls.key is missing or not a valid key pair"
		return certificate, []networkDiagnostic{{Code: "CERTIFICATE_INVALID", Severity: "warning", Resource: resource, Message: certificate.Reason}}
	}
	parsed, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		certificate.Status = "invalid"
		certificate.Reason = "tls.crt is not a valid X.509 certificate"
		return certificate, []networkDiagnostic{{Code: "CERTIFICATE_INVALID", Severity: "warning", Resource: resource, Message: certificate.Reason}}
	}
	certificate.Status = "valid"
	certificate.Subject = parsed.Subject.String()
	certificate.Issuer = parsed.Issuer.String()
	certificate.DNSNames = parsed.DNSNames
	certificate.NotBefore = parsed.NotBefore.UTC().Format(time.RFC3339)
	certificate.NotAfter = parsed.NotAfter.UTC().Format(time.RFC3339)
	now := time.Now()
	if now.Before(parsed.NotBefore) || now.After(parsed.NotAfter) {
		certificate.Status = "expired"
		certificate.Reason = "certificate is expired or not yet valid"
		return certificate, []networkDiagnostic{{Code: "CERTIFICATE_EXPIRED", Severity: "blocked", Resource: resource, Message: certificate.Reason}}
	}
	if hostname != "" {
		if err := parsed.VerifyHostname(hostname); err != nil {
			certificate.Status = "hostname-mismatch"
			certificate.Reason = err.Error()
			return certificate, []networkDiagnostic{{Code: "CERTIFICATE_HOSTNAME_MISMATCH", Severity: "warning", Resource: resource, Message: certificate.Reason}}
		}
	}
	rawCA, _ := base64.StdEncoding.DecodeString(secret.Data["ca.crt"])
	trustStatus, diagnostics := verifyCertificateTrust(pair, parsed, rawCA, hostname, resource)
	certificate.TrustStatus = trustStatus
	return certificate, diagnostics
}

func verifyCertificateTrust(pair tls.Certificate, leaf *x509.Certificate, rawCA []byte, hostname, resource string) (string, []networkDiagnostic) {
	fmt.Printf("DEBUG rawCA len=%d first=%q\n", len(rawCA), string(rawCA[:min(len(rawCA), 30)]))
	intermediates := x509.NewCertPool()
	for _, raw := range pair.Certificate[1:] {
		if intermediate, err := x509.ParseCertificate(raw); err == nil {
			intermediates.AddCert(intermediate)
		}
	}
	roots := x509.NewCertPool()
	explicitCA := len(rawCA) > 0
	if explicitCA {
		addedCA := false
		for len(rawCA) > 0 {
			block, rest := pem.Decode(rawCA)
			if block == nil {
				break
			}
			if block.Type != "CERTIFICATE" {
				rawCA = rest
				continue
			}
			certificate, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return "invalid", []networkDiagnostic{{Code: "CERTIFICATE_CA_INVALID", Severity: "warning", Resource: resource, Message: "ca.crt contains an invalid X.509 certificate"}}
			}
			roots.AddCert(certificate)
			addedCA = true
			rawCA = rest
		}
		if !addedCA {
			return "invalid", []networkDiagnostic{{Code: "CERTIFICATE_CA_INVALID", Severity: "warning", Resource: resource, Message: "ca.crt does not contain a usable CA certificate"}}
		}
	} else {
		systemRoots, err := x509.SystemCertPool()
		if err != nil {
			return "unverified", nil
		}
		roots = systemRoots
	}
	options := x509.VerifyOptions{Roots: roots, Intermediates: intermediates, DNSName: hostname}
	if _, err := leaf.Verify(options); err != nil {
		if explicitCA {
			return "untrusted", []networkDiagnostic{{Code: "CERTIFICATE_UNTRUSTED", Severity: "blocked", Resource: resource, Message: "certificate does not validate against the supplied ca.crt"}}
		}
		return "unverified", nil
	}
	return "trusted", nil
}

func mapK8sItems(body []byte) []map[string]any {
	var list struct {
		Items []map[string]any `json:"items"`
	}
	if json.Unmarshal(body, &list) != nil {
		return nil
	}
	return list.Items
}

func mapObject(value any) map[string]any {
	if object, ok := value.(map[string]any); ok {
		return object
	}
	return map[string]any{}
}

func arrayValue(value any) []any {
	if array, ok := value.([]any); ok {
		return array
	}
	return nil
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case json.Number:
		return typed.String()
	case float64:
		return fmt.Sprintf("%g", typed)
	default:
		return ""
	}
}

func stringArray(value any) []string {
	raw := arrayValue(value)
	result := make([]string, 0, len(raw))
	for _, item := range raw {
		if text := stringValue(item); text != "" {
			result = append(result, text)
		}
	}
	return result
}

func stringMapValue(value any) map[string]string {
	object := mapObject(value)
	result := make(map[string]string, len(object))
	for key, item := range object {
		result[key] = stringValue(item)
	}
	return result
}

func k8sCondition(item map[string]any, conditionType string) (string, string) {
	status := mapObject(item["status"])
	if value, reason := conditionStatus(status["conditions"], conditionType); value != "" {
		return value, reason
	}
	// HTTPRoute controllers report conditions per parent under status.parents[].
	for _, rawParent := range arrayValue(status["parents"]) {
		if value, reason := conditionStatus(mapObject(rawParent)["conditions"], conditionType); value != "" {
			return value, reason
		}
	}
	return "", ""
}

func conditionStatus(conditions any, conditionType string) (string, string) {
	for _, raw := range arrayValue(conditions) {
		condition := mapObject(raw)
		if stringValue(condition["type"]) == conditionType {
			return stringValue(condition["status"]), stringValue(condition["reason"])
		}
	}
	return "", ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
