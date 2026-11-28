package observer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDiscoverNodesIncludesEphemeralStorageAndPodCount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/nodes":
			_, _ = w.Write([]byte(`{"items":[{"metadata":{"name":"node-1","uid":"uid-1","labels":{"topology.kubernetes.io/zone":"az-1"}},"status":{"nodeInfo":{"kubeletVersion":"v1.30.0","architecture":"amd64","osImage":"Ubuntu 24.04"},"allocatable":{"cpu":"4","memory":"8Gi","ephemeral-storage":"100Gi"},"conditions":[{"type":"Ready","status":"True"}]}},{"metadata":{"name":"node-2","uid":"uid-2"},"status":{"nodeInfo":{"kubeletVersion":"v1.30.0","architecture":"amd64","osImage":"Ubuntu 24.04"},"allocatable":{"cpu":"4","memory":"8Gi","ephemeral-storage":"100Gi"},"conditions":[{"type":"Ready","status":"True"}]}}]}`))
		case "/api/v1/pods":
			_, _ = w.Write([]byte(`{"items":[{"spec":{"nodeName":"node-1"}},{"spec":{"nodeName":"node-1"}},{"spec":{"nodeName":"node-2"}},{"spec":{"nodeName":""}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	discovery := NewKubeDiscoveryWithClient(server.URL, "fixture-token", server.Client())
	nodes, err := discovery.DiscoverNodes(context.Background(), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 {
		t.Fatalf("nodes = %d", len(nodes))
	}
	if nodes[0].Resources["podCount"] != 2 || nodes[1].Resources["podCount"] != 1 {
		t.Fatalf("pod counts = %d/%d", nodes[0].Resources["podCount"], nodes[1].Resources["podCount"])
	}
	if nodes[0].Resources["ephemeralStorageBytes"] <= 0 {
		t.Fatalf("ephemeral storage = %d", nodes[0].Resources["ephemeralStorageBytes"])
	}
}
