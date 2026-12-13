package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/fabriziosalmi/logos/internal/cache"
	"github.com/fabriziosalmi/logos/internal/config"
	"github.com/fabriziosalmi/logos/internal/handler"
	"github.com/fabriziosalmi/logos/internal/middleware"
	"github.com/fabriziosalmi/logos/internal/svg"
	"github.com/fabriziosalmi/logos/web"
	"github.com/go-chi/chi/v5"
)

const version = "1.0.0"

func main() {
	// Without arguments (the container entrypoint) the binary is the server.
	if len(os.Args) == 1 {
		serve()
		return
	}
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

func serve() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, cfgPath, err := loadConfig("")
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	if cfgPath == "" {
		slog.Info("no config file found, using built-in defaults")
	}

	// Validate config
	if err := config.Validate(cfg); err != nil {
		slog.Error("invalid config", "error", err)
		os.Exit(1)
	}

	// Load icon packs (Lucide 1694 + Heroicons 324)
	for _, pack := range iconPacks {
		svg.LoadIconPack(pack, web.IconsFS, "icons/"+pack)
	}

	// Init multi-tier cache
	tc := cache.NewTiered(cfg.Cache)

	handler.InitHandlers(cfg, tc)

	// Pre-warm: render all registered app favicons into all cache tiers
	for name, app := range cfg.Apps {
		anim := app.Animation
		if anim == "" {
			anim = cfg.Defaults.Animation
		}
		theme := app.Theme
		if theme == "" {
			theme = cfg.Defaults.Theme
		}
		shape := app.Shape
		if shape == "" {
			shape = cfg.Defaults.Shape
		}
		opts := svg.RenderOptions{
			Format:    "favicon",
			Scene:     "pure",
			Color1:    app.Color,
			Animation: anim,
			Theme:     theme,
			Shape:     shape,
			A11yTitle: true,
			Text:      svg.TextParams{Title: app.Title},
		}
		result := svg.Render(opts)
		key := cache.KeyFromRequest(
			opts.Format, opts.Scene, opts.Color1, "", opts.Animation,
			opts.Theme, opts.Shape, "", "", opts.Text.Title, "", "",
			0, 0, 0, 1.0, 0, false, false,
		)
		tc.Set(key, result.SVG, result.ETag)
		slog.Info("pre-warmed", "app", name)
	}

	r := chi.NewRouter()

	// Global middleware
	r.Use(middleware.Recover)
	r.Use(middleware.Logger(logger))
	r.Use(middleware.CORS(cfg.CORS))
	r.Use(middleware.Security(cfg.Security))
	r.Use(middleware.RateLimit(cfg.Security.RateLimit))

	if cfg.Delivery.Compression.Gzip {
		r.Use(middleware.Gzip)
	}

	r.Get("/healthz", handler.Health)
	r.Get("/api/v4/icons", handler.IconList)

	r.With(middleware.AdminOnly(cfg.Server.AdminKey)).Get("/cache/stats", handler.CacheStats)
	r.With(middleware.AdminOnly(cfg.Server.AdminKey)).Post("/cache/purge", handler.CachePurge)

	// Generative: prompt → procedural SVG → SVG
	r.Route("/api/v4/gen", func(r chi.Router) {
		r.Use(middleware.CacheSWR(cfg.Cache))
		r.Get("/render", handler.GenRender)     // ?prompt=cyberpunk+hacker+glowing&format=avatar
		r.Get("/resolve", handler.GenResolve)   // ?prompt=... → JSON params (debug)
	})

	r.Route("/api/v4/render", func(r chi.Router) {
		r.Use(middleware.CacheSWR(cfg.Cache))
		r.Get("/{format}/{scene}/{color1}/{animation}", handler.V4)
		r.Get("/{format}/{scene}/{color1}/{color2}/{animation}", handler.V4)
	})

	r.Route("/api/favicon", func(r chi.Router) {
		r.Use(middleware.CacheSWR(cfg.Cache))
		r.Get("/{color1}/{animation}", handler.V3)
		r.Get("/{color1}/{color2}/{animation}", handler.V3)
	})

	if len(cfg.Apps) > 0 {
		r.Route("/app", func(r chi.Router) {
			r.Use(middleware.CacheSWR(cfg.Cache))
			appHandler := handler.App(cfg.Apps, cfg.Defaults)
			r.Get("/{name}/{format}", appHandler)
		})
	}

	if cfg.Cache.ImmutableStatic {
		r.With(middleware.CacheImmutable(cfg.Cache.StaleWhileRevalidate)).
			Handle("/static/*", http.StripPrefix("/static/", handler.StaticFiles(web.FS)))
	} else {
		r.Handle("/static/*", http.StripPrefix("/static/", handler.StaticFiles(web.FS)))
	}

	dashboardHandler := handler.Dashboard(web.FS)
	r.Get("/", dashboardHandler)
	r.Get("/css/*", dashboardHandler)
	r.Get("/js/*", dashboardHandler)

	srv := &http.Server{
		Addr:         cfg.Addr(),
		Handler:      r,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)

	go func() {
		slog.Info("logos api starting",
			"addr", cfg.Addr(),
			"version", version,
			"apps", len(cfg.Apps),
		)
		fmt.Printf("\n  Logos API v%s\n  http://%s\n\n", version, cfg.Addr())
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	<-done
	slog.Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	srv.Shutdown(ctx)
}
