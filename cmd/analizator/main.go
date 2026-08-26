package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rinat1313/analizator_zakupok/internal/analyzer"
	"github.com/rinat1313/analizator_zakupok/internal/api"
	"github.com/rinat1313/analizator_zakupok/internal/bootlog"
	"github.com/rinat1313/analizator_zakupok/internal/config"
	"github.com/rinat1313/analizator_zakupok/internal/lmpool"
	"github.com/rinat1313/analizator_zakupok/internal/lmstudio"
	"github.com/rinat1313/analizator_zakupok/internal/store"
)

func main() {
	cfg := config.Load()
	boot := bootlog.Start(cfg.BootLogDir)
	boot.Printf("init service analizator_zakupok")
	boot.Printf("http_addr=%s tenders_root=%s checklists_dir=%s prompts_dir=%s boot_log_dir=%s",
		cfg.HTTPAddr, cfg.TendersRoot, cfg.ChecklistsDir, cfg.PromptsDir, cfg.BootLogDir)
	if err := cfg.Validate(); err != nil {
		boot.Printf("config validate error: %v", err)
		log.Fatalf("config: %v", err)
	}

	if err := os.MkdirAll(cfg.TendersRoot, 0o755); err != nil {
		boot.Printf("tenders root %s: %v", cfg.TendersRoot, err)
		log.Fatalf("tenders root %s: %v", cfg.TendersRoot, err)
	}

	st, err := store.New(cfg.TendersRoot, cfg.DatabaseURL)
	if err != nil {
		boot.Printf("store: %v", err)
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	endpointsFile := os.Getenv("LM_STUDIO_ENDPOINTS_FILE")
	envURL, envURLSet := os.LookupEnv("LM_STUDIO_BASE_URL")
	if envURLSet {
		boot.Printf("env LM_STUDIO_ENDPOINTS_FILE=%q LM_STUDIO_BASE_URL=%q (fallback only if yaml base_url empty)", endpointsFile, envURL)
	} else {
		boot.Printf("env LM_STUDIO_ENDPOINTS_FILE=%q LM_STUDIO_BASE_URL=<unset>", endpointsFile)
	}

	pool, err := lmpool.Load(endpointsFile, lmstudio.Options{
		BaseURL:     cfg.LMStudioBaseURL,
		APIKey:      cfg.LMStudioAPIKey,
		Model:       cfg.LMStudioModel,
		Timeout:     cfg.LMStudioTimeout,
		Temperature: cfg.Temperature,
		MaxTokens:   cfg.MaxTokens,
	})
	if err != nil {
		boot.Printf("lmpool: %v", err)
		log.Fatalf("lmpool: %v", err)
	}
	info := pool.Info()
	boot.Printf("%s", info.BootLine())
	if !info.FileRead {
		boot.Printf("lm config file missing — mount ./configs:/app/configs or set LM_STUDIO_BASE_URL")
	}
	if info.InDocker && info.Rewritten {
		boot.Printf("lm warning: loopback rewritten to host.docker.internal (Docker Desktop host-gateway 192.168.65.254, not a LAN LLM). Analysis will call that host. For LM Studio on another machine set the live endpoints[0].base_url in %s to the LAN IP and restart", info.FilePath)
	}

	probeCtx, probeCancel := context.WithTimeout(context.Background(), 5*time.Second)
	probeURL, probeErr := pool.Probe(probeCtx)
	probeCancel()
	if probeErr != nil {
		boot.Printf("lm probe GET %s error: %v", probeURL, probeErr)
	} else {
		boot.Printf("lm probe GET %s ok", probeURL)
	}

	runCtx, runCancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer runCancel()
	pool.StartHealth(runCtx)
	boot.Printf("lmpool mode=single_exclusive max_parallel=%d", pool.MaxParallel())

	svc := analyzer.New(cfg, pool, st)
	srv := api.New(cfg, svc, st, pool).WithStartupLog(boot.Text)

	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           logRequests(srv.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		boot.Printf("listening on %s tenders=%s llm=%s model=%s exclusive=1",
			cfg.HTTPAddr, cfg.TendersRoot, pool.BaseURL(), pool.Model())
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	<-runCtx.Done()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	log.Println("shutdown complete")
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start))
	})
}
