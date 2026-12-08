package config

import "os"

const (
	DefaultBaseURL  = "https://dave.webbhalsa.com"
	SessionFilePath = ".dave/session"
)

type Config struct {
	BaseURL string
	APIKey  string
}

func Load() *Config {
	baseURL := os.Getenv("DAVE_HOST")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Config{
		BaseURL: baseURL,
		APIKey:  os.Getenv("DAVE_API_KEY"),
	}
}

func (c *Config) HasAPIKey() bool {
	return c.APIKey != ""
}
