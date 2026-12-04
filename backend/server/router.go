package server

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"
	"github.com/jmoiron/sqlx"

	"keepcrumb/backend/config"
	"keepcrumb/backend/handlers"
	"keepcrumb/backend/middleware"
	"keepcrumb/backend/vault"
)

// NewRouter builds the complete HTTP handler. It lives outside main so tests
// can exercise the real routes against a temporary database.
func NewRouter(cfg *config.Config, db *sqlx.DB) http.Handler {
	vaultSvc := vault.NewService(db, vault.NewKeyring([]byte(cfg.VaultPepper), 2))
	authHandler := handlers.NewAuthHandler(db, cfg, vaultSvc)
	notesHandler := handlers.NewNotesHandler(db, vaultSvc, cfg.AttachmentsDir)
	setupHandler := handlers.NewSetupHandler(db, cfg)
	attachmentsHandler := handlers.NewAttachmentsHandler(db, cfg.AttachmentsDir, cfg.MaxUploadBytes)
	adminHandler := handlers.NewAdminHandler(db, cfg.AttachmentsDir)
	tagsHandler := handlers.NewTagsHandler(db)

	r := chi.NewRouter()

	r.Use(middleware.RealIP(cfg.TrustedProxies))
	r.Use(chiMiddleware.RequestID)
	r.Use(chiMiddleware.Logger)
	r.Use(chiMiddleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowOriginFunc:  cfg.IsOriginAllowed,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "Content-Disposition", "X-Client-Type", "Range"},
		ExposedHeaders:   []string{"Content-Disposition", "Content-Range", "Accept-Ranges"},
		AllowCredentials: true,
		MaxAge:           300,
	}))
	r.Use(securityHeaders(cfg.CookieSecure))

	// JSON endpoints get a 30 s budget. Upload/download stream large bodies
	// and rely on the http.Server Read/WriteTimeout instead.
	jsonTimeout := chiMiddleware.Timeout(30 * time.Second)

	r.Group(func(r chi.Router) {
		r.Use(jsonTimeout)
		r.Use(httprate.LimitByIP(cfg.AuthRateLimitPerMin, time.Minute))

		r.Get("/api/setup/status", setupHandler.Status)
		r.Post("/api/setup", setupHandler.Initialize)

		r.Post("/api/auth/register", authHandler.Register)
		r.Post("/api/auth/login", authHandler.Login)
		r.Post("/api/auth/refresh", authHandler.Refresh)
		r.Post("/api/auth/logout", authHandler.Logout)
	})

	r.Group(func(r chi.Router) {
		r.Use(middleware.Auth(cfg.JWTSecret))
		r.Use(httprate.LimitByIP(cfg.APIRateLimitPerMin, time.Minute))

		r.Post("/api/notes/{id}/attachments", attachmentsHandler.Upload)
		r.Get("/api/attachments/{id}/content", attachmentsHandler.Serve)

		r.Group(func(r chi.Router) {
			r.Use(jsonTimeout)

			r.Get("/api/auth/me", authHandler.Me)
			r.Post("/api/auth/vault", authHandler.SetupVault)
			r.Patch("/api/auth/vault", authHandler.SetVaultCredential)
			r.Post("/api/auth/vault/migrate", authHandler.MigrateVault)

			r.Get("/api/notes", notesHandler.List)
			r.Post("/api/notes", notesHandler.Create)
			r.Get("/api/notes/{id}", notesHandler.Get)
			r.Put("/api/notes/{id}", notesHandler.Update)
			r.Delete("/api/notes/{id}", notesHandler.Delete)
			r.Post("/api/notes/{id}/unlock", notesHandler.Unlock)

			r.Get("/api/notes/{id}/attachments", attachmentsHandler.List)
			r.Delete("/api/attachments/{id}", attachmentsHandler.Delete)

			r.Get("/api/tags", tagsHandler.List)
			r.Post("/api/tags", tagsHandler.Create)
			r.Put("/api/tags/{id}", tagsHandler.Update)
			r.Delete("/api/tags/{id}", tagsHandler.Delete)

			r.Get("/api/admin/users", adminHandler.ListUsers)
			r.Post("/api/admin/users", adminHandler.CreateUser)
			r.Put("/api/admin/users/{id}", adminHandler.UpdateUser)
			r.Delete("/api/admin/users/{id}", adminHandler.DeleteUser)

			r.Get("/api/admin/settings", adminHandler.GetSettings)
			r.Put("/api/admin/settings/self-registration", adminHandler.UpdateSelfRegistration)
		})
	})

	r.Get("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	if cfg.WebDir != "" {
		r.NotFound(webHandler(cfg.WebDir))
	}

	return r
}

// securityHeaders sets headers suitable for a JSON API. HSTS is sent only when
// the deployment is HTTPS (signalled by CookieSecure); browsers ignore it on HTTP.
func securityHeaders(hsts bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=31536000")
			}
			next.ServeHTTP(w, r)
		})
	}
}
