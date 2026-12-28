package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	configDirName  = ".unbox"
	configFileName = "config.json"

	defaultWebhookMethod      = "POST"
	defaultWebhookTimeoutSecs = 10
	defaultWebhookAttempts    = 3
	defaultWebhookContentType = "application/json"
)

// WebhookConfig describes a single outbound HTTP endpoint that is notified
// whenever a new track is detected. Zero values fall back to the defaults
// above, so the minimum viable entry is just a name and a URL.
type WebhookConfig struct {
	Name           string            `json:"name"`
	URL            string            `json:"url"`
	Method         string            `json:"method,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	ContentType    string            `json:"contentType,omitempty"`
	BodyTemplate   string            `json:"bodyTemplate,omitempty"`
	IncludeArtwork bool              `json:"includeArtwork,omitempty"`
	TimeoutSeconds int               `json:"timeoutSeconds,omitempty"`
	MaxAttempts    int               `json:"maxAttempts,omitempty"`
	Disabled       bool              `json:"disabled,omitempty"`
}

// Config is the on-disk configuration, loaded from ~/.unbox/config.json
// (override with the UNBOX_CONFIG environment variable).
type Config struct {
	SeratoUserID string          `json:"seratoUserId,omitempty"`
	Webhooks     []WebhookConfig `json:"webhooks,omitempty"`
}

// configPath resolves the location of config.json.
func configPath() (string, error) {
	if override := strings.TrimSpace(os.Getenv("UNBOX_CONFIG")); override != "" {
		return override, nil
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not resolve home directory: %w", err)
	}

	return filepath.Join(homeDir, configDirName, configFileName), nil
}

// LoadConfig reads config.json. A missing file is not an error: it yields an
// empty config so that unbox keeps working exactly as it did before.
func LoadConfig() (Config, string, error) {
	var cfg Config

	path, err := configPath()
	if err != nil {
		return cfg, "", err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, path, nil
		}
		return cfg, path, fmt.Errorf("could not read %s: %w", path, err)
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, path, fmt.Errorf("could not parse %s: %w", path, err)
	}

	return cfg, path, nil
}

// Save writes config.json atomically with owner-only permissions. Webhook
// entries can carry API tokens in their headers, so the file must not be
// world-readable.
func (c Config) Save() error {
	path, err := configPath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("could not create config directory: %w", err)
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode config: %w", err)
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("could not write config: %w", err)
	}

	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("could not replace config: %w", err)
	}

	return nil
}

// normalized returns a copy of the webhook with defaults applied.
func (w WebhookConfig) normalized() WebhookConfig {
	if w.Method == "" {
		w.Method = defaultWebhookMethod
	} else {
		w.Method = strings.ToUpper(w.Method)
	}

	if w.ContentType == "" {
		w.ContentType = defaultWebhookContentType
	}

	if w.TimeoutSeconds <= 0 {
		w.TimeoutSeconds = defaultWebhookTimeoutSecs
	}

	if w.MaxAttempts <= 0 {
		w.MaxAttempts = defaultWebhookAttempts
	}

	if w.Name == "" {
		w.Name = w.URL
	}

	return w
}

// validate rejects entries that could not possibly work, so that a typo in the
// config surfaces as a log line at startup rather than as silent inaction.
func (w WebhookConfig) validate() error {
	if strings.TrimSpace(w.URL) == "" {
		return fmt.Errorf("url is required")
	}

	parsed, err := url.Parse(w.URL)
	if err != nil {
		return fmt.Errorf("url is not valid: %w", err)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("url scheme must be http or https, got %q", parsed.Scheme)
	}

	if parsed.Host == "" {
		return fmt.Errorf("url is missing a host")
	}

	switch w.Method {
	case "POST", "PUT", "PATCH", "GET":
	default:
		return fmt.Errorf("unsupported method %q", w.Method)
	}

	return nil
}
