package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppPort      string
	CronSpec     string
	TargetDomain string

	TargetIPs  []string
	FilterByIP bool
	AutoIP     bool

	ExtraHosts     []string
	WordlistFile   string
	MaxWorkers     int
	HTTPTimeoutSec int
	DatabaseURL    string
}

func Parse() Config {
	mw, _ := strconv.Atoi(get("MAX_WORKERS", "80"))
	ht, _ := strconv.Atoi(get("HTTP_TIMEOUT_SECONDS", "10"))

	return Config{
		AppPort:        get("APP_PORT", "8080"),
		CronSpec:       get("SCAN_CRON", "@every 1h"),
		TargetDomain:   get("TARGET_DOMAIN", ""),


		FilterByIP: asBool(get("FILTER_BY_IP", "true")), 
		AutoIP:     asBool(get("AUTO_IP", "true")),
		TargetIPs:  splitCSV(get("TARGET_IPS", "")),

		ExtraHosts:     splitCSV(get("EXTRA_HOSTS", "")),
		WordlistFile:   get("WORDLIST_FILE", "/wordlists/small.txt"),
		MaxWorkers:     mw,
		HTTPTimeoutSec: ht,
		DatabaseURL:    get("DATABASE_URL", ""),
	}
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func asBool(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
