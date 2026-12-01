package httpserver

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
)

type contextKey string

const (
	userIDKey    contextKey = "user_id"
	tenantIDKey  contextKey = "tenant_id"
	sessionIDKey contextKey = "session_id"
	rolesKey     contextKey = "roles"
)

type UserContext struct {
	UserID    uuid.UUID
	TenantID  uuid.UUID
	Roles     []string
	SessionID uuid.UUID
}

func ContextWithUser(r *http.Request, user UserContext) *http.Request {
	ctx := context.WithValue(r.Context(), userIDKey, user.UserID)
	if user.SessionID != uuid.Nil {
		ctx = context.WithValue(ctx, sessionIDKey, user.SessionID)
	}
	if len(user.Roles) > 0 {
		ctx = context.WithValue(ctx, rolesKey, user.Roles)
	}
	if user.TenantID != uuid.Nil {
		ctx = context.WithValue(ctx, tenantIDKey, user.TenantID)
	}
	return r.WithContext(ctx)
}

func TenantFromContext(ctx context.Context) (uuid.UUID, bool) {
	value, ok := ctx.Value(tenantIDKey).(uuid.UUID)
	return value, ok
}

func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	value, ok := ctx.Value(userIDKey).(uuid.UUID)
	return value, ok
}

func SessionIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	value, ok := ctx.Value(sessionIDKey).(uuid.UUID)
	return value, ok
}

func RolesFromContext(ctx context.Context) []string {
	value, _ := ctx.Value(rolesKey).([]string)
	return value
}

func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
	}
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}
