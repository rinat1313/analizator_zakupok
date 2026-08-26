package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config — настройки сервиса анализа закупок.
type Config struct {
	HTTPAddr string

	// Данные парсера (общий volume с ZakupkiParser).
	TendersRoot string

	// LM Studio OpenAI-compatible API.
	LMStudioBaseURL string
	LMStudioAPIKey  string
	LMStudioModel   string
	LMStudioTimeout time.Duration
	Temperature     float64
	MaxTokens       int
	DoseMaxTokens   int // короткий ответ на порцию
	SynthMaxTokens  int // итоговый синтез

	// Дозированная подача текста в модель.
	PageChars          int // legacy
	DosePages          int // legacy
	ContextBudgetChars int // legacy (rune budget); новый путь — TokenBudget*

	// Лимиты входного контекста LLM (токены).
	TokenBudgetSafe int // целевой потолок (31k)
	TokenBudgetHard int // абсолютный запрет (32k)

	// Legacy chunking (не используется новым пайплайном, оставлены для совместимости env).
	ChunkSize    int
	ChunkOverlap int
	MaxChunks    int

	// Чек-листы и промпты.
	ChecklistsDir string
	PromptsDir    string
	DefaultList   string

	DatabaseURL string
	Concurrency int
	BootLogDir  string
}

// Load читает конфиг из переменных окружения.
func Load() Config {
	cfg := Config{
		HTTPAddr:           env("HTTP_ADDR", ":8088"),
		TendersRoot:        env("TENDERS_ROOT", "/data/tenders"),
		LMStudioBaseURL:    strings.TrimRight(env("LM_STUDIO_BASE_URL", "http://127.0.0.1:1234/v1"), "/"),
		LMStudioAPIKey:     env("LM_STUDIO_API_KEY", "lm-studio"),
		LMStudioModel:      env("LM_STUDIO_MODEL", "local-model"),
		LMStudioTimeout:    envDuration("LM_STUDIO_TIMEOUT", 5*time.Minute),
		Temperature:        envFloat("LM_TEMPERATURE", 0.2),
		MaxTokens:          envInt("LM_MAX_TOKENS", 2048),
		DoseMaxTokens:      envInt("DOSE_MAX_TOKENS", 1600),
		SynthMaxTokens:     envInt("SYNTH_MAX_TOKENS", 2000),
		PageChars:          envInt("PAGE_CHARS", 1800),
		DosePages:          envInt("DOSE_PAGES", 5),
		ContextBudgetChars: envInt("CONTEXT_BUDGET_CHARS", 10000),
		TokenBudgetSafe:    envInt("TOKEN_BUDGET_SAFE", 31000),
		TokenBudgetHard:    envInt("TOKEN_BUDGET_HARD", 32000),
		ChunkSize:          envInt("CHUNK_SIZE", 3500),
		ChunkOverlap:       envInt("CHUNK_OVERLAP", 250),
		MaxChunks:          envInt("MAX_CHUNKS", 40),
		ChecklistsDir:      env("CHECKLISTS_DIR", "configs/checklists"),
		PromptsDir:         env("PROMPTS_DIR", "configs/prompts"),
		DefaultList:        env("DEFAULT_CHECKLIST", "default"),
		DatabaseURL:        env("DATABASE_URL", ""),
		Concurrency:        envInt("CONCURRENCY", 1),
		BootLogDir:         env("BOOT_LOG_DIR", "logs"),
	}
	if cfg.DoseMaxTokens <= 0 {
		cfg.DoseMaxTokens = 400
	}
	if cfg.SynthMaxTokens <= 0 {
		cfg.SynthMaxTokens = 900
	}
	if cfg.PageChars < 400 {
		cfg.PageChars = 400
	}
	if cfg.DosePages < 1 {
		cfg.DosePages = 1
	}
	if cfg.ContextBudgetChars < 800 {
		cfg.ContextBudgetChars = 800
	}
	if cfg.TokenBudgetHard <= 0 || cfg.TokenBudgetHard > 32000 {
		cfg.TokenBudgetHard = 32000
	}
	if cfg.TokenBudgetSafe <= 0 {
		cfg.TokenBudgetSafe = 31000
	}
	if cfg.TokenBudgetSafe >= cfg.TokenBudgetHard {
		cfg.TokenBudgetSafe = cfg.TokenBudgetHard - 1000
	}
	if cfg.ChunkOverlap >= cfg.ChunkSize {
		cfg.ChunkOverlap = cfg.ChunkSize / 5
	}
	if cfg.Concurrency < 1 {
		cfg.Concurrency = 1
	}
	return cfg
}

func (c Config) Validate() error {
	if c.TendersRoot == "" {
		return fmt.Errorf("TENDERS_ROOT is required")
	}
	if c.LMStudioBaseURL == "" {
		// допускается пустой BASE_URL, если задан файл endpoints
		if strings.TrimSpace(os.Getenv("LM_STUDIO_ENDPOINTS_FILE")) == "" {
			if _, err := os.Stat("configs/lm_studio.yaml"); err != nil {
				return fmt.Errorf("LM_STUDIO_BASE_URL or configs/lm_studio.yaml is required")
			}
		}
	}
	return nil
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func envFloat(key string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return n
}

func envDuration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
