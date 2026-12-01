package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/anthonyrosalestech/yotzen-services/internal/platform/database"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrEmailAlreadyExists = errors.New("email already exists")
)

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RegisterRequest struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type LoginResponse struct {
	AccessToken string       `json:"access_token"`
	ExpiresAt   time.Time    `json:"expires_at"`
	User        LoginUser    `json:"user"`
	Tenants     []TenantInfo `json:"tenants"`
}

type LoginUser struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
}

type TenantInfo struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
	Role string    `json:"role"`
}

type Service struct {
	db         *database.DB
	jwtSecret  string
	ttlMinutes int
}

func NewService(db *database.DB, jwtSecret string, ttlMinutes int) *Service {
	return &Service{db: db, jwtSecret: jwtSecret, ttlMinutes: ttlMinutes}
}

func (s *Service) Register(ctx context.Context, input RegisterRequest) (*LoginResponse, error) {
	input.Email = strings.ToLower(strings.TrimSpace(input.Email))
	input.FirstName = strings.TrimSpace(input.FirstName)
	input.LastName = strings.TrimSpace(input.LastName)

	if _, err := mail.ParseAddress(input.Email); err != nil || input.Email != strings.TrimSpace(input.Email) {
		return nil, errors.New("valid email is required")
	}
	if len(input.Password) < 8 {
		return nil, errors.New("password must contain at least 8 characters")
	}
	if input.FirstName == "" || input.LastName == "" {
		return nil, errors.New("first name and last name are required")
	}

	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var userID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO users.profiles (email, first_name, last_name, is_email_verified, is_active)
		VALUES ($1, $2, $3, FALSE, TRUE)
		RETURNING id`, input.Email, input.FirstName, input.LastName).Scan(&userID)
	if err != nil {
		if strings.Contains(err.Error(), "profiles_email_key") || strings.Contains(err.Error(), "duplicate key") {
			return nil, ErrEmailAlreadyExists
		}
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO users.auth_identities (user_id, provider, password_hash, is_primary, is_active)
		VALUES ($1, 'email', $2, TRUE, TRUE)`, userID, string(passwordHash)); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO users.user_preferences (user_id)
		VALUES ($1)`, userID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO users.security_settings (user_id)
		VALUES ($1)`, userID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return s.Login(ctx, LoginRequest{Email: input.Email, Password: input.Password})
}

func (s *Service) Login(ctx context.Context, input LoginRequest) (*LoginResponse, error) {
	var user LoginUser
	var passwordHash string
	err := s.db.Pool.QueryRow(ctx, `
		SELECT p.id, p.email::text, p.first_name, p.last_name, ai.password_hash
		FROM users.profiles p
		JOIN users.auth_identities ai ON ai.user_id = p.id
		WHERE p.email = $1
		  AND p.is_active = TRUE
		  AND ai.is_active = TRUE
		  AND ai.provider = 'email'
		LIMIT 1`, input.Email).Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &passwordHash)
	if err == pgx.ErrNoRows {
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(input.Password)) != nil {
		return nil, ErrInvalidCredentials
	}

	rows, err := s.db.Pool.Query(ctx, `
		SELECT o.id, o.name, o.slug, r.name
		FROM tenants.members m
		JOIN tenants.organizations o ON o.id = m.tenant_id
		JOIN tenants.roles r ON r.id = m.role_id
		WHERE m.user_id = $1 AND m.status = 'active' AND o.status = 'active'
		ORDER BY o.name`, user.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tenants := make([]TenantInfo, 0)
	for rows.Next() {
		var tenant TenantInfo
		if err := rows.Scan(&tenant.ID, &tenant.Name, &tenant.Slug, &tenant.Role); err != nil {
			return nil, err
		}
		tenants = append(tenants, tenant)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	expiresAt := time.Now().Add(time.Duration(s.ttlMinutes) * time.Minute)
	sessionID := uuid.New()
	claims := jwt.MapClaims{
		"sub": user.ID.String(),
		"jti": sessionID.String(),
		"exp": expiresAt.Unix(),
		"iat": time.Now().Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256([]byte(sessionID.String()))
	refreshHash := hex.EncodeToString(hash[:])
	if _, err := s.db.Pool.Exec(ctx, `
		INSERT INTO users.user_sessions (
			user_id, refresh_token_hash, expires_at, last_accessed_at
		) VALUES ($1, $2, $3, CURRENT_TIMESTAMP)`,
		user.ID, refreshHash, expiresAt); err != nil {
		return nil, err
	}

	return &LoginResponse{
		AccessToken: signed,
		ExpiresAt:   expiresAt,
		User:        user,
		Tenants:     tenants,
	}, nil
}
