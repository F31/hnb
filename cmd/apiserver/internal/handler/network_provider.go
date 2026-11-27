package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/apiserver/internal/response"
	"github.com/F31/hnb/pkg/core"
	corestore "github.com/F31/hnb/pkg/core/store"
	"github.com/google/uuid"
)

const networkProviderBodyLimit = 4 << 10

var networkProviderVersionPattern = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+$`)

var supportedNetworkProviders = map[string]bool{"calico": true, "cilium": true, "kube-ovn": true}

type NetworkProviderHandler struct {
	db    *sql.DB
	store *corestore.ProviderBindingStore
}

type networkProviderBindingInput struct {
	Provider string `json:"provider"`
	Version  string `json:"version"`
}

func NewNetworkProviderHandler(db *sql.DB) *NetworkProviderHandler {
	return &NetworkProviderHandler{db: db, store: corestore.NewProviderBindingStore(db)}
}

func (h *NetworkProviderHandler) List(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	items, err := h.store.ListByCluster(clusterID)
	if err != nil {
		response.InternalError(w, "list network providers")
		return
	}
	if items == nil {
		items = []core.ProviderBinding{}
	}
	response.Success(w, map[string]any{"items": items})
}

func (h *NetworkProviderHandler) Upsert(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	var input networkProviderBindingInput
	decoder := json.NewDecoder(io.LimitReader(r.Body, networkProviderBodyLimit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		response.BadRequest(w, "network provider request is invalid")
		return
	}
	input.Provider = strings.TrimSpace(input.Provider)
	input.Version = strings.TrimSpace(input.Version)
	if !supportedNetworkProviders[input.Provider] || !networkProviderVersionPattern.MatchString(input.Version) {
		response.BadRequest(w, "provider and pinned version are required")
		return
	}
	var targetType string
	if err := h.db.QueryRowContext(r.Context(), `SELECT COALESCE(target_type,'kubernetes') FROM runtime_targets WHERE id=$1`, clusterID).Scan(&targetType); err != nil || targetType != "kubernetes" {
		response.BadRequest(w, "network providers require a Kubernetes target")
		return
	}
	var conflicting int
	if err := h.db.QueryRowContext(r.Context(), `
		SELECT count(*) FROM provider_bindings
		WHERE cluster_id=$1 AND provider<>$2`, clusterID, input.Provider).Scan(&conflicting); err != nil {
		response.InternalError(w, "check network provider conflicts")
		return
	}
	if conflicting > 0 {
		response.Error(w, http.StatusConflict, response.CodeConflict, "another network provider binding exists; uninstall it before installing a replacement")
		return
	}
	binding := &core.ProviderBinding{
		ID: uuid.NewString(), ClusterID: clusterID, Provider: input.Provider, Version: input.Version,
		Phase: core.PhasePending, CreatedAt: time.Now().UTC(),
	}
	existing, err := h.store.GetByClusterAndProvider(clusterID, input.Provider)
	if err == nil {
		if existing.Phase == core.PhaseReady && existing.Version == input.Version {
			response.Success(w, existing)
			return
		}
		if existing.Phase == core.PhaseUninstalling {
			response.Error(w, http.StatusConflict, response.CodeConflict, "network provider uninstall is pending")
			return
		}
		binding.ID, binding.CreatedAt = existing.ID, existing.CreatedAt
	} else if !errors.Is(err, sql.ErrNoRows) {
		response.InternalError(w, "get network provider")
		return
	}
	if err := h.store.Upsert(binding); err != nil {
		response.InternalError(w, "save network provider")
		return
	}
	response.Success(w, binding)
}

func (h *NetworkProviderHandler) Delete(w http.ResponseWriter, r *http.Request) {
	clusterID := r.PathValue("id")
	if !requireClusterAccess(h.db, w, r, clusterID, "") {
		return
	}
	provider := strings.TrimSpace(r.PathValue("provider"))
	if !supportedNetworkProviders[provider] {
		response.NotFound(w, "network provider not found")
		return
	}
	binding, err := h.store.GetByClusterAndProvider(clusterID, provider)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			response.NotFound(w, "network provider not found")
			return
		}
		response.InternalError(w, "get network provider")
		return
	}
	if binding.Phase == core.PhaseUninstalling {
		response.Success(w, binding)
		return
	}
	if err := h.store.UpdatePhase(binding.ID, core.PhaseUninstalling, binding.HealthFailures, ""); err != nil {
		response.InternalError(w, "save network provider")
		return
	}
	binding.Phase = core.PhaseUninstalling
	response.Success(w, binding)
}
