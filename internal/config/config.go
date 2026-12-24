package config

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// Config holds all runtime configuration, loaded from environment variables.
type Config struct {
	Addr           string        // HTTP listen address
	DataDir        string        // directory holding the SQLite file
	AdminPassword  string        // admin password (required unless AdminToken set)
	AdminToken     string        // optional static API token instead of password
	DefaultRefresh time.Duration // default feed refresh interval
	FetchTimeout   time.Duration // per-article fetch timeout
	FetchJitter    time.Duration // max jitter added between per-host fetches
	FetchSpacing   time.Duration // minimum spacing between fetches to the same host
	UserAgent      string
	FallbackImage  string // default image URL for items with no image of their own
	DBPath         string

	// Headless browser for rules with fetch mode "browser".
	BrowserPath    string        // Chromium/Chrome binary; "" = browser fetching unavailable
	BrowserTimeout time.Duration // whole-page budget for one browser fetch
	BrowserWait    time.Duration // extra settle time after the load event
	BrowserMax     int           // concurrent browser tabs
}

// browserCandidates are the binary names DetectBrowser looks up on PATH, in
// order. Alpine ships both chromium-browser and chromium.
var browserCandidates = []string{"chromium-browser", "chromium", "google-chrome", "google-chrome-stable"}

// DetectBrowser returns the first Chromium/Chrome binary found on PATH, or
// "" when there is none.
func DetectBrowser() string {
	for _, name := range browserCandidates {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

// Load reads configuration from the environment, applying defaults from the spec.
func Load() (*Config, error) {
	cfg := &Config{
		Addr:           env("FTRSS_ADDR", "0.0.0.0:8080"),
		DataDir:        env("FTRSS_DATA_DIR", "/data"),
		AdminPassword:  os.Getenv("FTRSS_ADMIN_PASSWORD"),
		AdminToken:     os.Getenv("FTRSS_ADMIN_TOKEN"),
		DefaultRefresh: envDuration("FTRSS_DEFAULT_REFRESH", 60*time.Minute),
		FetchTimeout:   envDuration("FTRSS_FETCH_TIMEOUT", 20*time.Second),
		FetchJitter:    envDuration("FTRSS_FETCH_JITTER", 3*time.Second),
		FetchSpacing:   envDuration("FTRSS_FETCH_SPACING", 2*time.Second),
		UserAgent:      env("FTRSS_USER_AGENT", "rss-scraper/1.0 (+self-hosted; respectful fetcher)"),
		FallbackImage:  os.Getenv("FTRSS_FALLBACK_IMAGE"),
		BrowserPath:    os.Getenv("FTRSS_BROWSER_PATH"),
		BrowserTimeout: envDuration("FTRSS_BROWSER_TIMEOUT", 30*time.Second),
		BrowserWait:    envDuration("FTRSS_BROWSER_WAIT", 2*time.Second),
		BrowserMax:     envInt("FTRSS_BROWSER_MAX", 2),
	}
	if cfg.BrowserPath == "" {
		cfg.BrowserPath = DetectBrowser()
	}
	if cfg.AdminPassword == "" && cfg.AdminToken == "" {
		return nil, fmt.Errorf("FTRSS_ADMIN_PASSWORD or FTRSS_ADMIN_TOKEN must be set")
	}
	cfg.DBPath = cfg.DataDir + "/fulltextrss.db"
	return cfg, nil
}
