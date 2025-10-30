package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// ConfigData represents configuration structure
type ConfigData struct {
	Database struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		User     string `json:"user"`
		Password string `json:"password"`
		DBName   string `json:"dbname"`
		SSLMode  string `json:"sslmode"`
	} `json:"database"`
	Etherscan struct {
		BaseURL       string `json:"base_url"`
		ChainID       int    `json:"chain_id"`
		TargetAddress string `json:"target_address"`
		StartBlock    int64  `json:"start_block"`
		EndBlock      int64  `json:"end_block"`
		APIKey        string `json:"api_key"`
	} `json:"etherscan"`
	App struct {
		PageSize             int `json:"page_size"`
		RateLimitSeconds     int `json:"rate_limit_seconds"`
		ErrorRetryMinutes    int `json:"error_retry_minutes"`
		CycleWaitMinutes     int `json:"cycle_wait_minutes"`
		RequestTimeoutSeconds int `json:"request_timeout_seconds"`
		MaxRetries           int `json:"max_retries"`
	} `json:"app"`
}

// LoadConfig loads configuration from JSON file
func LoadConfig(filename string) (*ConfigData, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	var config ConfigData
	err = json.Unmarshal(data, &config)
	if err != nil {
		return nil, err
	}

	return &config, nil
}

// BuildDatabaseURL creates database connection string
func (c *ConfigData) BuildDatabaseURL() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=%s",
		c.Database.User,
		c.Database.Password,
		c.Database.Host,
		c.Database.Port,
		c.Database.DBName,
		c.Database.SSLMode)
}

// GetAPIKey gets API key from config file first, then from environment variable as fallback
func (c *ConfigData) GetAPIKey() string {
	// First try to get from config file
	if c.Etherscan.APIKey != "" && c.Etherscan.APIKey != "YOUR_ETHERSCAN_API_KEY_HERE" {
		return c.Etherscan.APIKey
	}

	// Fallback to environment variable
	return os.Getenv("ETHERSCAN_API_KEY")
}
