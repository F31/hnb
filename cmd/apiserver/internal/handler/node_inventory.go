package handler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
)

var prometheusNodeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)

type nodeDiskItem struct {
	Name       string `json:"name"`
	Type       string `json:"type"`
	Model      string `json:"model"`
	Capacity   string `json:"capacity"`
	MountPoint string `json:"mountPoint"`
}

type nodeNicItem struct {
	Name   string  `json:"name"`
	MAC    string  `json:"mac"`
	Status string  `json:"status"`
	Type   string  `json:"type"`
	IP     *string `json:"ip"`
	Speed  *string `json:"speed"`
}

type prometheusSample struct {
	Metric map[string]string
	Value  float64
}

func (h *ClusterMonitoringHandler) vector(ctx context.Context, query string) ([]prometheusSample, error) {
	result, err := h.request(ctx, "/api/v1/query", url.Values{"query": {query}})
	if err != nil {
		return nil, err
	}
	samples := make([]prometheusSample, 0, len(result.Data.Result))
	for _, item := range result.Data.Result {
		value, ok := sampleValue(item.Value)
		if !ok {
			continue
		}
		samples = append(samples, prometheusSample{Metric: item.Metric, Value: value})
	}
	return samples, nil
}

type nodeSelector struct {
	labels string
	name   string
	ip     string
}

func (s nodeSelector) metric(metric, filters string) string {
	queries := make([]string, 0, 2)
	if s.ip != "" {
		queries = append(queries, fmt.Sprintf(`%s{%s,instance=~"^%s:.*"%s}`, metric, s.labels, regexp.QuoteMeta(s.ip), filters))
	}
	queries = append(queries, fmt.Sprintf(`%s{%s,nodename=%q%s}`, metric, s.labels, s.name, filters))
	return strings.Join(queries, " or ")
}

func (h *ClusterMonitoringHandler) nodeQuery(w http.ResponseWriter, r *http.Request) (nodeSelector, bool) {
	if !h.enabled(w) {
		return nodeSelector{}, false
	}
	labels, ok := h.clusterLabels(r.Context(), w, r)
	if !ok {
		return nodeSelector{}, false
	}
	var name, ip string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT name, COALESCE(ip_address, '') FROM runtime_target_nodes
		WHERE target_id = $1 AND deleted_at IS NULL AND (id::text = $2 OR name = $2)
		LIMIT 1`, r.PathValue("id"), r.PathValue("nodeId")).Scan(&name, &ip)
	if errors.Is(err, sql.ErrNoRows) {
		response.NotFound(w, "node not found")
		return nodeSelector{}, false
	}
	if err != nil {
		response.InternalError(w, err.Error())
		return nodeSelector{}, false
	}
	if !prometheusNodeName.MatchString(name) {
		response.Error(w, http.StatusBadGateway, response.CodeConflict, "node name cannot be queried")
		return nodeSelector{}, false
	}
	return nodeSelector{labels: labels, name: name, ip: ip}, true
}

func (h *ClusterMonitoringHandler) NodeDisks(w http.ResponseWriter, r *http.Request) {
	selector, ok := h.nodeQuery(w, r)
	if !ok {
		return
	}
	filesystems, err := h.vector(r.Context(), selector.metric("node_filesystem_size_bytes", `,fstype!~"tmpfs|overlay|squashfs|nsfs|ramfs"`))
	if err != nil {
		response.Error(w, http.StatusBadGateway, response.CodeConflict, "node disk metrics unavailable")
		return
	}
	models, _ := h.vector(r.Context(), selector.metric("node_disk_info", ""))
	modelByDevice := map[string]string{}
	rotationalByDevice := map[string]string{}
	for _, sample := range models {
		device := sample.Metric["device"]
		modelByDevice[device] = sample.Metric["model"]
		rotationalByDevice[device] = sample.Metric["rotational"]
	}
	seen := map[string]bool{}
	items := make([]nodeDiskItem, 0, len(filesystems))
	for _, sample := range filesystems {
		device := sample.Metric["device"]
		mount := sample.Metric["mountpoint"]
		if device == "" && mount == "" {
			continue
		}
		key := device + "|" + mount
		if seen[key] {
			continue
		}
		seen[key] = true
		diskType := "disk"
		if rotationalByDevice[baseDevice(device)] == "0" {
			diskType = "ssd"
		} else if rotationalByDevice[baseDevice(device)] == "1" {
			diskType = "hdd"
		}
		items = append(items, nodeDiskItem{
			Name: device, Type: diskType, Model: modelByDevice[baseDevice(device)],
			Capacity: formatBytes(sample.Value), MountPoint: mount,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].MountPoint < items[j].MountPoint })
	response.Success(w, map[string]any{"items": items})
}

func (h *ClusterMonitoringHandler) NodeNICs(w http.ResponseWriter, r *http.Request) {
	selector, ok := h.nodeQuery(w, r)
	if !ok {
		return
	}
	infos, err := h.vector(r.Context(), selector.metric("node_network_info", ""))
	if err != nil {
		response.Error(w, http.StatusBadGateway, response.CodeConflict, "node network metrics unavailable")
		return
	}
	speeds, _ := h.vector(r.Context(), selector.metric("node_network_speed_bytes", ""))
	speedByDevice := map[string]float64{}
	for _, sample := range speeds {
		speedByDevice[sample.Metric["device"]] = sample.Value
	}
	addresses, _ := h.vector(r.Context(), selector.metric("node_network_address_info", ""))
	ipByDevice := map[string]string{}
	for _, sample := range addresses {
		address := strings.TrimSpace(sample.Metric["address"])
		if address == "" || strings.HasPrefix(address, "127.") || address == "::1" {
			continue
		}
		if _, exists := ipByDevice[sample.Metric["device"]]; !exists {
			ipByDevice[sample.Metric["device"]] = strings.Split(address, "/")[0]
		}
	}
	items := make([]nodeNicItem, 0, len(infos))
	seen := map[string]bool{}
	for _, sample := range infos {
		device := sample.Metric["device"]
		if device == "" || seen[device] {
			continue
		}
		seen[device] = true
		status := "unavailable"
		if sample.Metric["operstate"] == "up" {
			status = "available"
		}
		nicType := sample.Metric["duplex"]
		if nicType == "" {
			nicType = "ethernet"
		}
		item := nodeNicItem{Name: device, MAC: sample.Metric["address"], Status: status, Type: nicType}
		if ip := ipByDevice[device]; ip != "" {
			item.IP = &ip
		}
		if bytesPerSecond := speedByDevice[device]; bytesPerSecond > 0 {
			speed := formatBitRate(bytesPerSecond * 8)
			item.Speed = &speed
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	response.Success(w, map[string]any{"items": items})
}

func baseDevice(device string) string {
	device = strings.TrimPrefix(device, "/dev/")
	for len(device) > 0 && device[len(device)-1] >= '0' && device[len(device)-1] <= '9' {
		device = device[:len(device)-1]
	}
	return device
}

func formatBytes(value float64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	if value <= 0 || math.IsNaN(value) {
		return "0 B"
	}
	index := 0
	for value >= 1024 && index < len(units)-1 {
		value /= 1024
		index++
	}
	return strconv.FormatFloat(value, 'f', 1, 64) + " " + units[index]
}

func formatBitRate(bitsPerSecond float64) string {
	units := []string{"bps", "Kbps", "Mbps", "Gbps", "Tbps"}
	value := bitsPerSecond
	index := 0
	for value >= 1000 && index < len(units)-1 {
		value /= 1000
		index++
	}
	return strconv.FormatFloat(value, 'f', 0, 64) + " " + units[index]
}
