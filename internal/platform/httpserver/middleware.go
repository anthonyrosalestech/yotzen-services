package httpserver

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/anthonyrosalestech/yotzen-services/internal/platform/database"
)

func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "unexpected server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		_ = start
	})
}

func CORS(origins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowed[strings.TrimSuffix(strings.TrimSpace(origin), "/")] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.TrimSuffix(r.Header.Get("Origin"), "/")
			if _, ok := allowed[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			}
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Tenant-ID")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func TenantContext(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tenantHeader := r.Header.Get("X-Tenant-ID")
		if tenantHeader == "" {
			next.ServeHTTP(w, r)
			return
		}
		tenantID, err := uuid.Parse(tenantHeader)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "INVALID_TENANT", "X-Tenant-ID must be a valid UUID")
			return
		}
		user := UserContext{TenantID: tenantID}
		next.ServeHTTP(w, ContextWithUser(r, user))
	})
}

func JWTAuth(db *database.DB, secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authorization := r.Header.Get("Authorization")
			parts := strings.Fields(authorization)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "authorization bearer token is required")
				return
			}

			token, err := jwt.Parse(parts[1], func(token *jwt.Token) (any, error) {
				if token.Method != jwt.SigningMethodHS256 {
					return nil, jwt.ErrSignatureInvalid
				}
				return []byte(secret), nil
			})
			if err != nil || !token.Valid {
				WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid or expired token")
				return
			}

			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid token claims")
				return
			}
			sub, _ := claims["sub"].(string)
			userID, err := uuid.Parse(sub)
			if err != nil {
				WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid user identity")
				return
			}
			jti, _ := claims["jti"].(string)
			sessionID, err := uuid.Parse(jti)
			if err != nil {
				WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "invalid session identity")
				return
			}

			hash := sha256.Sum256([]byte(sessionID.String()))
			refreshHash := hex.EncodeToString(hash[:])
			var isRevoked bool
			var expiresAt time.Time
			err = db.Pool.QueryRow(r.Context(), `
				SELECT is_revoked, expires_at
				FROM users.user_sessions
				WHERE refresh_token_hash = $1 AND user_id = $2
				LIMIT 1`, refreshHash, userID).Scan(&isRevoked, &expiresAt)
			if err != nil || isRevoked || expiresAt.Before(time.Now()) {
				WriteError(w, http.StatusUnauthorized, "SESSION_REVOKED", "session is revoked or no longer active")
				return
			}

			user := UserContext{UserID: userID, SessionID: sessionID}
			if tenantHeader := r.Header.Get("X-Tenant-ID"); tenantHeader != "" {
				tenantID, err := uuid.Parse(tenantHeader)
				if err != nil {
					WriteError(w, http.StatusBadRequest, "INVALID_TENANT", "X-Tenant-ID must be a valid UUID")
					return
				}
				user.TenantID = tenantID
			}
			next.ServeHTTP(w, ContextWithUser(r, user))
		})
	}
}

func TenantMembership(db *database.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenantID, hasTenant := TenantFromContext(r.Context())
			if !hasTenant {
				next.ServeHTTP(w, r)
				return
			}
			userID, hasUser := UserIDFromContext(r.Context())
			if !hasUser {
				WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user context is missing")
				return
			}

			var roleName string
			err := db.Pool.QueryRow(r.Context(), `
				SELECT r.name
				FROM tenants.members m
				JOIN tenants.roles r ON r.id = m.role_id
				WHERE m.tenant_id = $1
				  AND m.user_id = $2
				  AND m.status = 'active'
				  AND r.tenant_id = m.tenant_id
				LIMIT 1`, tenantID, userID).Scan(&roleName)
			if err != nil {
				WriteError(w, http.StatusForbidden, "TENANT_ACCESS_DENIED", "user is not an active member of the requested tenant")
				return
			}

			user := UserContext{UserID: userID, TenantID: tenantID, Roles: []string{roleName}}
			if sessionID, ok := SessionIDFromContext(r.Context()); ok {
				user.SessionID = sessionID
			}
			next.ServeHTTP(w, ContextWithUser(r, user))
		})
	}
}

func Authorization(db *database.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path
			if strings.Contains(path, "/tenants/organizations") || strings.Contains(path, "/billing/plans") {
				userID, ok := UserIDFromContext(r.Context())
				if !ok {
					WriteError(w, http.StatusUnauthorized, "UNAUTHORIZED", "authenticated user context is missing")
					return
				}
				var metadata []byte
				err := db.Pool.QueryRow(r.Context(), `SELECT metadata FROM users.profiles WHERE id = $1`, userID).Scan(&metadata)
				if err != nil || !strings.Contains(string(metadata), "super_admin") {
					WriteError(w, http.StatusForbidden, "FORBIDDEN", "only a YOTZEN super administrator can access this resource")
					return
				}
			}

			tenantID, hasTenant := TenantFromContext(r.Context())
			if hasTenant && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
				allowed := false
				for _, role := range RolesFromContext(r.Context()) {
					switch strings.ToLower(strings.TrimSpace(role)) {
					case "admin", "administrator", "manager", "owner", "super_admin":
						allowed = true
					}
				}
				if !allowed {
					WriteError(w, http.StatusForbidden, "FORBIDDEN", "your role cannot perform this operation")
					return
				}
				_ = tenantID
			}
			next.ServeHTTP(w, r)
		})
	}
}

type rateWindow struct {
	count   int
	resetAt time.Time
	mu      sync.Mutex
}

var rateWindows sync.Map

func RateLimit(limit int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				host = r.RemoteAddr
			}
			now := time.Now()
			value, _ := rateWindows.LoadOrStore(host, &rateWindow{resetAt: now.Add(window)})
			entry := value.(*rateWindow)
			entry.mu.Lock()
			entry.count++
			if now.After(entry.resetAt) {
				entry.count = 1
				entry.resetAt = now.Add(window)
			}
			if entry.count > limit {
				entry.mu.Unlock()
				w.Header().Set("Retry-After", "60")
				WriteError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests")
				return
			}
			entry.mu.Unlock()
			next.ServeHTTP(w, r)
		})
	}
}

func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func LimitRequestBody(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > maxBytes {
				WriteError(w, http.StatusRequestEntityTooLarge, "REQUEST_TOO_LARGE", "request body is too large")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}
