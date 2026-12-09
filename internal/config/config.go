// Package config loads connection settings without making network requests.
package config

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Argo struct {
	Server    string
	Namespace string
	Token     string
}

type S3 struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	ForcePathStyle  bool
}

type Registry struct {
	URL      string
	Username string
	Password string
	Token    string
}

type Config struct {
	CredentialStore string
	SimScopeURL     string
	HelperImage     string
	Argo            Argo
	S3              S3
	Registry        Registry
	HTTPTimeout     time.Duration
}

// Load takes an environment lookup so callers can layer .env values underneath
// process environment values without mutating the process environment.
func Load(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, fallback string) string {
		if value, ok := lookup(key); ok {
			return value
		}
		return fallback
	}
	c := Config{
		CredentialStore: get("CREDENTIALS_STORE", "environment"),
		SimScopeURL:     get("SIMSCOPE_URL", ""),
		HelperImage:     get("SIMWORKFLOW_HELPER_IMAGE", ""),
		Argo:            Argo{Server: get("ARGO_WORKFLOW_SERVER", ""), Namespace: get("ARGO_WORKFLOW_NAMESPACE", "argo"), Token: get("ARGO_WORKFLOW_TOKEN", "")},
		S3:              s3Settings(get),
		Registry:        Registry{URL: get("REGISTRY_URL", ""), Username: get("REGISTRY_USERNAME", ""), Password: get("REGISTRY_PASSWORD", ""), Token: get("REGISTRY_TOKEN", "")},
	}
	if c.CredentialStore != "keyring" && c.CredentialStore != "environment" {
		return Config{}, fmt.Errorf("CREDENTIALS_STORE must be keyring or environment")
	}
	for _, entry := range []struct{ key, value string }{
		{"ARGO_WORKFLOW_SERVER", c.Argo.Server}, {"S3_ENDPOINT", c.S3.Endpoint}, {"REGISTRY_URL", c.Registry.URL}, {"SIMSCOPE_URL", c.SimScopeURL},
	} {
		if entry.key == "SIMSCOPE_URL" && entry.value == "" {
			continue
		}
		if err := validateURL(entry.key, entry.value); err != nil {
			return Config{}, err
		}
	}
	if strings.TrimSpace(c.Argo.Namespace) == "" {
		return Config{}, fmt.Errorf("ARGO_WORKFLOW_NAMESPACE is required")
	}
	if err := validateS3Fields(c.S3); err != nil {
		return Config{}, err
	}
	if err := validateRegistryAuth(c.Registry); err != nil {
		return Config{}, err
	}
	var err error
	c.S3.ForcePathStyle, err = strconv.ParseBool(get("S3_FORCE_PATH_STYLE", "true"))
	if err != nil {
		return Config{}, fmt.Errorf("S3_FORCE_PATH_STYLE must be a boolean")
	}
	c.HTTPTimeout, err = parseHTTPTimeout(get("HTTP_TIMEOUT", "30s"))
	if err != nil {
		return Config{}, err
	}
	return c, nil
}

func s3Settings(get func(string, string) string) S3 {
	return S3{
		Endpoint: get("S3_ENDPOINT", ""), Region: get("S3_REGION", "us-east-1"),
		Bucket: get("S3_BUCKET", ""), AccessKeyID: get("S3_ACCESS_KEY_ID", ""),
		SecretAccessKey: get("S3_SECRET_ACCESS_KEY", ""), SessionToken: get("S3_SESSION_TOKEN", ""),
	}
}

// LoadS3 loads the settings needed by commands that only access S3.
func LoadS3(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, fallback string) string {
		if value, ok := lookup(key); ok {
			return value
		}
		return fallback
	}
	c := Config{CredentialStore: get("CREDENTIALS_STORE", "environment"), S3: s3Settings(get)}
	if c.CredentialStore != "keyring" && c.CredentialStore != "environment" {
		return Config{}, fmt.Errorf("CREDENTIALS_STORE must be keyring or environment")
	}
	if err := validateURL("S3_ENDPOINT", c.S3.Endpoint); err != nil {
		return Config{}, err
	}
	if err := validateS3Fields(c.S3); err != nil {
		return Config{}, err
	}
	var err error
	c.S3.ForcePathStyle, err = strconv.ParseBool(get("S3_FORCE_PATH_STYLE", "true"))
	if err != nil {
		return Config{}, fmt.Errorf("S3_FORCE_PATH_STYLE must be a boolean")
	}
	c.HTTPTimeout, err = parseHTTPTimeout(get("HTTP_TIMEOUT", "30s"))
	if err != nil {
		return Config{}, err
	}
	return c, nil
}

func validateS3Fields(s S3) error {
	for _, entry := range []struct{ key, value string }{
		{"S3_REGION", s.Region}, {"S3_BUCKET", s.Bucket},
		{"S3_ACCESS_KEY_ID", s.AccessKeyID}, {"S3_SECRET_ACCESS_KEY", s.SecretAccessKey},
	} {
		if strings.TrimSpace(entry.value) == "" {
			return fmt.Errorf("%s is required", entry.key)
		}
	}
	return nil
}

func validateURL(key, value string) error {
	u, err := url.Parse(value)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%s must be an http(s) URL without credentials, query, or fragment", key)
	}
	return nil
}

func parseHTTPTimeout(value string) (time.Duration, error) {
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf("HTTP_TIMEOUT must be a positive duration such as 30s")
	}
	return duration, nil
}

// LoadArgo permits operational list/stop commands even when storage credentials
// are absent or unavailable. Opening watch from the list loads its own config.
func LoadArgo(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, fallback string) string {
		if value, ok := lookup(key); ok {
			return value
		}
		return fallback
	}
	c := Config{CredentialStore: get("CREDENTIALS_STORE", "environment"), Argo: Argo{Server: get("ARGO_WORKFLOW_SERVER", ""), Namespace: get("ARGO_WORKFLOW_NAMESPACE", "argo"), Token: get("ARGO_WORKFLOW_TOKEN", "")}}
	if c.CredentialStore != "keyring" && c.CredentialStore != "environment" {
		return Config{}, fmt.Errorf("CREDENTIALS_STORE must be keyring or environment")
	}
	if err := validateURL("ARGO_WORKFLOW_SERVER", c.Argo.Server); err != nil {
		return Config{}, err
	}
	if strings.TrimSpace(c.Argo.Namespace) == "" {
		return Config{}, fmt.Errorf("ARGO_WORKFLOW_NAMESPACE is required")
	}
	var err error
	c.HTTPTimeout, err = parseHTTPTimeout(get("HTTP_TIMEOUT", "30s"))
	if err != nil {
		return Config{}, err
	}
	return c, nil
}

func validateRegistryAuth(registry Registry) error {
	if (registry.Username == "") != (registry.Password == "") {
		return fmt.Errorf("REGISTRY_USERNAME and REGISTRY_PASSWORD must be set together")
	}
	if registry.Token != "" && registry.Username != "" {
		return fmt.Errorf("REGISTRY_TOKEN cannot be combined with REGISTRY_USERNAME/REGISTRY_PASSWORD")
	}
	return nil
}

// LoadRegistry is sufficient for building/publishing an agent image; unrelated
// Argo and S3 settings and credentials are neither required nor validated.
func LoadRegistry(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, fallback string) string {
		if value, ok := lookup(key); ok {
			return value
		}
		return fallback
	}
	c := Config{CredentialStore: get("CREDENTIALS_STORE", "environment"), Registry: Registry{URL: get("REGISTRY_URL", ""), Username: get("REGISTRY_USERNAME", ""), Password: get("REGISTRY_PASSWORD", ""), Token: get("REGISTRY_TOKEN", "")}}
	if c.CredentialStore != "keyring" && c.CredentialStore != "environment" {
		return Config{}, fmt.Errorf("CREDENTIALS_STORE must be keyring or environment")
	}
	if err := validateURL("REGISTRY_URL", c.Registry.URL); err != nil {
		return Config{}, err
	}
	if err := validateRegistryAuth(c.Registry); err != nil {
		return Config{}, err
	}
	var err error
	c.HTTPTimeout, err = parseHTTPTimeout(get("HTTP_TIMEOUT", "30s"))
	if err != nil {
		return Config{}, err
	}
	return c, nil
}
