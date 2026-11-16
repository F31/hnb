package handler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/tunnel"
)

type ProxyHandler struct {
	tunnelServer *tunnel.TunnelServer
	db           *sql.DB
}

func NewProxyHandler(db *sql.DB, ts *tunnel.TunnelServer) *ProxyHandler {
	return &ProxyHandler{db: db, tunnelServer: ts}
}

func (h *ProxyHandler) ProxyRequest(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("cluster_id")
	path := r.PathValue("path")
	if clusterID == "" || path == "" {
		response.BadRequest(w, "cluster_id and path are required")
		return
	}
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		response.BadRequest(w, "read body")
		return
	}
	headers := proxyHeaders(r.Header)
	req := proxyRequestPayload(r, path, headers, body)
	if req.RequestID == "" {
		req.RequestID = fmt.Sprintf("proxy-%s-%d", clusterID, len(body))
	}
	resp, err := h.tunnelServer.ProxyRequest(clusterID, req)
	if err != nil {
		remote, remoteErr := h.proxyRemote(clusterID, req)
		if remoteErr != nil {
			response.Error(w, http.StatusBadGateway, 50200, fmt.Sprintf("%v; proxy fanout: %v", err, remoteErr))
			return
		}
		resp = remote
	}
	responseHeaders := make(http.Header)
	for k, v := range resp.Headers {
		responseHeaders.Set(k, v)
	}
	for k, v := range proxyHeaders(responseHeaders) {
		w.Header().Set(k, v)
	}
	w.WriteHeader(resp.StatusCode)
	if resp.Body != nil {
		w.Write(resp.Body)
	}
}

func proxyRequestPayload(r *http.Request, path string, headers map[string]string, body []byte) *tunnel.RequestPayload {
	return &tunnel.RequestPayload{
		RequestID: r.Header.Get("X-Correlation-ID"),
		Method:    r.Method,
		Path:      path,
		RawQuery:  r.URL.RawQuery,
		Headers:   headers,
		Body:      body,
	}
}

func proxyHeaders(source http.Header) map[string]string {
	headers := make(map[string]string)
	for _, name := range []string{"Content-Type", "Accept", "If-Match", "Idempotency-Key", "X-Correlation-ID", "traceparent"} {
		if value := source.Get(name); value != "" {
			headers[name] = value
		}
	}
	return headers
}

func (h *ProxyHandler) ListAgents(w http.ResponseWriter, r *http.Request) {
	agents := h.tunnelServer.Registry().List()
	filtered := agents[:0]
	for _, agent := range agents {
		if clusterAccessibleTo(h.db, agent.ClusterID, trustedTenantID(r), "") {
			filtered = append(filtered, agent)
		}
	}
	data, _ := json.Marshal(filtered)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func (h *ProxyHandler) GetAgent(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("cluster_id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	agent, ok := h.tunnelServer.Registry().Get(clusterID)
	if !ok {
		response.NotFound(w, "agent not connected")
		return
	}
	data, _ := json.Marshal(agent.Info)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

type tunnelProxyWireResponse struct {
	StatusCode int               `json:"statusCode"`
	Headers    map[string]string `json:"headers"`
	Body       []byte            `json:"body"`
}

func (h *ProxyHandler) proxyRemote(clusterID string, req *tunnel.RequestPayload) (*tunnel.ResponsePayload, error) {
	urls := proxyRemoteURLs()
	if len(urls) == 0 {
		return nil, fmt.Errorf("tunnel-server fanout is not configured")
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 20 * time.Second}
	token := os.Getenv("TUNNEL_PROXY_TOKEN")
	var lastErr error
	for _, base := range urls {
		httpReq, err := http.NewRequest(http.MethodPost, strings.TrimRight(base, "/")+"/proxy/"+clusterID, bytes.NewReader(payload))
		if err != nil {
			lastErr = err
			continue
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if token != "" {
			httpReq.Header.Set("X-HNB-Tunnel-Proxy-Token", token)
		}
		resp, err := client.Do(httpReq)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("%s returned %d", base, resp.StatusCode)
			resp.Body.Close()
			continue
		}
		var wire tunnelProxyWireResponse
		err = json.NewDecoder(resp.Body).Decode(&wire)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		return &tunnel.ResponsePayload{StatusCode: wire.StatusCode, Headers: wire.Headers, Body: wire.Body}, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no tunnel-server endpoint owns agent %q", clusterID)
	}
	return nil, lastErr
}

func proxyRemoteURLs() []string {
	if raw := strings.TrimSpace(os.Getenv("TUNNEL_PROXY_URLS")); raw != "" {
		var urls []string
		for _, item := range strings.Split(raw, ",") {
			if item = strings.TrimSpace(item); item != "" {
				urls = append(urls, item)
			}
		}
		return urls
	}
	host := strings.TrimSpace(os.Getenv("TUNNEL_PROXY_HEADLESS_HOST"))
	if host == "" {
		return nil
	}
	addrs, err := net.LookupHost(host)
	if err != nil {
		return nil
	}
	urls := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		urls = append(urls, "http://"+addr+":9443")
	}
	return urls
}
