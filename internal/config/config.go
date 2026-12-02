package config

import (
	"bufio"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Addr         string
	BaseURL      string
	CookieSecret string
}

// Load reads a local .env file. Environment variables take precedence.
func Load() (Config, error) {
	values, err := readEnvFile(".env")
	if err != nil {
		return Config{}, err
	}

	get := func(key, fallback string) string {
		if value, ok := os.LookupEnv(key); ok {
			return value
		}
		if value, ok := values[key]; ok {
			return value
		}
		return fallback
	}

	cfg := Config{
		Addr:         get("ADDR", ":8080"),
		BaseURL:      strings.TrimRight(get("BASE_URL", "http://localhost:8080"), "/"),
		CookieSecret: get("COOKIE_SECRET", ""),
	}
	if strings.TrimSpace(cfg.CookieSecret) == "" || cfg.CookieSecret == "replace-with-a-random-secret" {
		return Config{}, fmt.Errorf("set COOKIE_SECRET to a random secret in .env or the environment")
	}
	if _, _, err := net.SplitHostPort(cfg.Addr); err != nil {
		return Config{}, fmt.Errorf("invalid ADDR: %w", err)
	}
	base, err := url.Parse(cfg.BaseURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Hostname() == "" ||
		base.User != nil || base.Path != "" || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" {
		return Config{}, fmt.Errorf("BASE_URL must be an absolute http(s) URL without a path, query or fragment")
	}
	return cfg, nil
}

// readEnvFile supports KEY=value lines and comments starting with #.
// Values are literal: quoting and shell expansion are not supported.
func readEnvFile(path string) (map[string]string, error) {
	values := make(map[string]string)
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return values, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open .env: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		key, value, ok := strings.Cut(text, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			return nil, fmt.Errorf("invalid .env entry on line %d", line)
		}
		values[key] = strings.TrimSpace(value)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read .env: %w", err)
	}
	return values, nil
}
