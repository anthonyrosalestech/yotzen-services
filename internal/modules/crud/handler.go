package crud

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/anthonyrosalestech/yotzen-services/internal/platform/httpserver"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(router chi.Router, resources []Resource) {
	for _, resource := range resources {
		resource := resource
		path := "/" + resource.Schema + "/" + resource.Table
		router.Route(path, func(route chi.Router) {
			route.Get("/", h.list(resource))
			route.Post("/", h.create(resource))
			route.Get("/{id}", h.get(resource))
			route.Put("/{id}", h.update(resource))
			route.Patch("/{id}", h.update(resource))
			route.Delete("/{id}", h.delete(resource))
		})
	}
}

func (h *Handler) tenantID(r *http.Request) (*uuid.UUID, bool) {
	tenantID, ok := httpserver.TenantFromContext(r.Context())
	if !ok {
		return nil, false
	}
	return &tenantID, true
}

func (h *Handler) requireTenant(w http.ResponseWriter, r *http.Request, resource Resource) (*uuid.UUID, bool) {
	if !resource.TenantScoped {
		return nil, true
	}
	tenantID, ok := h.tenantID(r)
	if !ok {
		httpserver.WriteError(w, http.StatusBadRequest, "TENANT_REQUIRED", "X-Tenant-ID header is required")
		return nil, false
	}
	return tenantID, true
}

func (h *Handler) list(resource Resource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.requireTenant(w, r, resource)
		if !ok {
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit < 1 || limit > 200 {
			limit = 50
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if offset < 0 {
			offset = 0
		}
		items, total, err := h.service.List(r.Context(), resource, tenantID, limit, offset, r.URL.Query().Get("q"))
		if err != nil {
			httpserver.WriteError(w, http.StatusInternalServerError, "DATABASE_ERROR", err.Error())
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, map[string]any{
			"data":       items,
			"pagination": map[string]int{"limit": limit, "offset": offset, "total": total},
		})
	}
}

func (h *Handler) get(resource Resource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.requireTenant(w, r, resource)
		if !ok {
			return
		}
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpserver.WriteError(w, http.StatusBadRequest, "INVALID_ID", "id must be a valid UUID")
			return
		}
		item, err := h.service.Get(r.Context(), resource, tenantID, id)
		if err == pgx.ErrNoRows {
			httpserver.WriteError(w, http.StatusNotFound, "NOT_FOUND", "resource not found")
			return
		}
		if err != nil {
			httpserver.WriteError(w, http.StatusInternalServerError, "DATABASE_ERROR", err.Error())
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, map[string]any{"data": item})
	}
}

func decodePayload(w http.ResponseWriter, r *http.Request) (map[string]any, bool) {
	defer r.Body.Close()
	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
		return nil, false
	}
	if payload == nil {
		httpserver.WriteError(w, http.StatusBadRequest, "INVALID_BODY", "request body must be a JSON object")
		return nil, false
	}
	return payload, true
}

func (h *Handler) create(resource Resource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.requireTenant(w, r, resource)
		if !ok {
			return
		}
		payload, ok := decodePayload(w, r)
		if !ok {
			return
		}
		item, err := h.service.Create(r.Context(), resource, tenantID, payload)
		if err != nil {
			if strings.HasPrefix(err.Error(), "unknown field ") {
				httpserver.WriteError(w, http.StatusBadRequest, "UNKNOWN_FIELD", err.Error())
				return
			}
			httpserver.WriteError(w, http.StatusBadRequest, "CREATE_FAILED", err.Error())
			return
		}
		httpserver.WriteJSON(w, http.StatusCreated, map[string]any{"data": item})
	}
}

func (h *Handler) update(resource Resource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.requireTenant(w, r, resource)
		if !ok {
			return
		}
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpserver.WriteError(w, http.StatusBadRequest, "INVALID_ID", "id must be a valid UUID")
			return
		}
		payload, ok := decodePayload(w, r)
		if !ok {
			return
		}
		item, err := h.service.Update(r.Context(), resource, tenantID, id, payload)
		if err == pgx.ErrNoRows {
			httpserver.WriteError(w, http.StatusNotFound, "NOT_FOUND", "resource not found")
			return
		}
		if err != nil {
			httpserver.WriteError(w, http.StatusBadRequest, "UPDATE_FAILED", err.Error())
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, map[string]any{"data": item})
	}
}

func (h *Handler) delete(resource Resource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tenantID, ok := h.requireTenant(w, r, resource)
		if !ok {
			return
		}
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpserver.WriteError(w, http.StatusBadRequest, "INVALID_ID", "id must be a valid UUID")
			return
		}
		if err := h.service.Delete(r.Context(), resource, tenantID, id); err == pgx.ErrNoRows {
			httpserver.WriteError(w, http.StatusNotFound, "NOT_FOUND", "resource not found")
			return
		} else if err != nil {
			httpserver.WriteError(w, http.StatusBadRequest, "DELETE_FAILED", err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
