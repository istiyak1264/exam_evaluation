package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/istiyak/exam-evaluation/internal/ai"
	"github.com/istiyak/exam-evaluation/internal/api"
	"github.com/istiyak/exam-evaluation/internal/auth"
	"github.com/istiyak/exam-evaluation/internal/config"
	"github.com/istiyak/exam-evaluation/internal/db"
	"github.com/istiyak/exam-evaluation/internal/storage"
	"github.com/istiyak/exam-evaluation/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	level := slog.LevelInfo
	if cfg.Env == "development" {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	if err := db.EnsureAuditGuard(ctx, pool); err != nil {
		// The API offers no way to delete or edit trail entries either way.
		logger.Warn("audit trail not locked in the database; it stays append-only through the API", "err", err)
	}

	files, err := storage.New(cfg.StorageDriver, cfg.StorageDir, cfg.S3Bucket, cfg.S3Region, cfg.S3Endpoint)
	if err != nil {
		return err
	}

	st := store.New(pool)
	if err := bootstrapAdmin(ctx, st, cfg, logger); err != nil {
		return err
	}

	srv := &api.Server{
		Cfg:     cfg,
		DB:      st,
		Tokens:  auth.NewManager(cfg.JWTSecret, cfg.AccessTTL, cfg.RefreshTTL),
		Files:   files,
		Log:     logger,
		Limiter: api.NewLimiter(10, time.Minute),
	}

	// Answers left mid-marking by a previous run are released for a retry.
	if err := st.ResetStuckAI(ctx); err != nil {
		return err
	}
	switch {
	case !cfg.AIEnabled:
		logger.Info("class-test AI marking disabled (set GEMINI_API_KEY for the free Gemini tier, or another AI key)")
	case cfg.AIProvider == "claude":
		srv.AI = ai.NewClaude(cfg.AIAPIKey, cfg.AIModel, cfg.AIEffort)
		logger.Info("class-test AI marking enabled", "provider", "claude", "model", cfg.AIModel, "effort", cfg.AIEffort)
	default:
		g := ai.NewOpenAICompat(cfg.AIBaseURL, cfg.AIAPIKey, cfg.AIModel)
		srv.AI = g
		mctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		model, err := g.ChooseModel(mctx)
		cancel()
		if err != nil {
			// Not fatal: the model is chosen again on first use.
			logger.Warn("class-test AI: could not choose a model yet", "provider", cfg.AIProvider, "err", err)
		} else {
			logger.Info("class-test AI marking enabled", "provider", cfg.AIProvider, "model", model)
		}
	}

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.Addr, "env", cfg.Env, "storage", cfg.StorageDriver)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return httpSrv.Shutdown(shutdownCtx)
	}
}

// bootstrapAdmin creates the single administrator from the environment
// (BOOTSTRAP_ADMIN_EMAIL / BOOTSTRAP_ADMIN_PASSWORD / BOOTSTRAP_ADMIN_NAME)
// when it does not exist yet. No identity or credential is compiled in.
func bootstrapAdmin(ctx context.Context, st *store.Store, cfg *config.Config, log *slog.Logger) error {
	if cfg.BootstrapEmail == "" && cfg.BootstrapPass == "" {
		return nil
	}
	if cfg.BootstrapEmail == "" || cfg.BootstrapPass == "" {
		return errors.New("BOOTSTRAP_ADMIN_EMAIL and BOOTSTRAP_ADMIN_PASSWORD must both be set")
	}
	if _, err := st.UserByEmail(ctx, cfg.BootstrapEmail); err == nil {
		return nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	hash, err := auth.HashPassword(cfg.BootstrapPass)
	if err != nil {
		return err
	}
	u, err := st.CreateUser(ctx, cfg.BootstrapEmail, hash, cfg.BootstrapName, string(auth.RoleAdmin))
	if err != nil {
		return err
	}
	log.Info("bootstrap admin created", "email", u.Email, "id", u.ID)
	return nil
}
