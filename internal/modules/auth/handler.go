package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/anthonyrosalestech/yotzen-services/internal/platform/httpserver"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var input LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
		return
	}
	input.Email = strings.TrimSpace(input.Email)
	if input.Email == "" || input.Password == "" {
		httpserver.WriteError(w, http.StatusBadRequest, "VALIDATION_ERROR", "email and password are required")
		return
	}
	result, err := h.service.Login(r.Context(), input)
	if err == ErrInvalidCredentials {
		httpserver.WriteError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "invalid email or password")
		return
	}
	if err != nil {
		httpserver.WriteError(w, http.StatusInternalServerError, "LOGIN_FAILED", err.Error())
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"data": result})
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var input RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, "INVALID_JSON", "request body must be valid JSON")
		return
	}

	result, err := h.service.Register(r.Context(), input)
	if err == ErrEmailAlreadyExists {
		httpserver.WriteError(w, http.StatusConflict, "EMAIL_EXISTS", "an account with this email already exists")
		return
	}
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, ErrInvalidCredentials) {
			status = http.StatusUnauthorized
		}
		httpserver.WriteError(w, status, "REGISTRATION_FAILED", err.Error())
		return
	}
	httpserver.WriteJSON(w, http.StatusCreated, map[string]any{"data": result})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	userID, ok := httpserver.UserIDFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user context is missing")
		return
	}
	var user LoginUser
	err := h.service.db.Pool.QueryRow(r.Context(), `
		SELECT id, email::text, first_name, last_name
		FROM users.profiles
		WHERE id = $1 AND is_active = TRUE`, userID).
		Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName)
	if err != nil {
		httpserver.WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user was not found")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"data": user})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	sessionID, ok := httpserver.SessionIDFromContext(r.Context())
	if ok {
		hash := sha256.Sum256([]byte(sessionID.String()))
		refreshHash := hex.EncodeToString(hash[:])
		_, _ = h.service.db.Pool.Exec(r.Context(), `
			UPDATE users.user_sessions
			SET is_revoked = TRUE
			WHERE refresh_token_hash = $1`, refreshHash)
	}
	w.WriteHeader(http.StatusNoContent)
}
