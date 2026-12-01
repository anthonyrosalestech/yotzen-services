package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anthonyrosalestech/yotzen-services/internal/modules/auth"
	"github.com/anthonyrosalestech/yotzen-services/internal/modules/crud"
	"github.com/anthonyrosalestech/yotzen-services/internal/platform/config"
	"github.com/anthonyrosalestech/yotzen-services/internal/platform/database"
	"github.com/anthonyrosalestech/yotzen-services/internal/platform/httpserver"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Connect(ctx, cfg.DatabaseURL, cfg.DatabasePoolMax)
	if err != nil {
		fmt.Fprintf(os.Stderr, "database connection failed: %v\n", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := db.VerifyTenantRLS(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "database security check failed: %v\n", err)
		os.Exit(1)
	}

	crudRepository := crud.NewRepository(db)
	crudService := crud.NewService(crudRepository)
	crudHandler := crud.NewHandler(crudService)

	authService := auth.NewService(db, cfg.JWTSecret, cfg.JWTTTLMinutes)
	authHandler := auth.NewHandler(authService)

	router := chi.NewRouter()
	router.Use(httpserver.Recovery)
	router.Use(httpserver.RequestLogger)
	router.Use(httpserver.CORS(cfg.CORSOrigins))
	router.Use(httpserver.SecurityHeaders)
	router.Use(httpserver.LimitRequestBody(1 << 20))
	router.Use(httpserver.RateLimit(300, time.Minute))

	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		httpserver.WriteJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"time":   time.Now().UTC(),
		})
	})

	router.Route("/api/v1", func(api chi.Router) {
		api.With(httpserver.RateLimit(10, time.Minute)).Post("/auth/login", authHandler.Login)
		api.With(httpserver.RateLimit(5, time.Minute)).Post("/auth/register", authHandler.Register)

		api.Group(func(protected chi.Router) {
			protected.Use(httpserver.JWTAuth(db, cfg.JWTSecret))
			protected.Use(httpserver.TenantMembership(db))
			protected.Use(httpserver.Authorization(db))
			protected.Get("/auth/me", authHandler.Me)
			protected.Post("/auth/logout", authHandler.Logout)
			crudHandler.RegisterRoutes(protected, crud.AllResources())
		})
	})

	server := &http.Server{
		Addr:              fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			fmt.Fprintf(os.Stderr, "graceful shutdown failed: %v\n", err)
		}
	}()

	fmt.Printf("Yotzen API listening on http://%s\n", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "server stopped: %v\n", err)
		os.Exit(1)
	}
}
