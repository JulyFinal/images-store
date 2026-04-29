package config

import (
	"log"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Port          string
	DBPath        string
	ImageTTL      time.Duration
	MaxMemoryMB   int64
	MaxStorageGB  int64
	AutoResetTTL  bool
}

func Load() *Config {
	_ = godotenv.Load() // Ignore error if .env doesn't exist

	cfg := &Config{
		Port:         getEnv("PORT", "8080"),
		DBPath:       getEnv("DB_PATH", "./data"),
		ImageTTL:     getEnvDuration("IMAGE_TTL", 28*24*time.Hour),
		MaxMemoryMB:  getEnvInt("MAX_MEMORY_MB", 1024),
		MaxStorageGB: getEnvInt("MAX_STORAGE_GB", 20),
		AutoResetTTL: getEnvBool("AUTO_RESET_TTL", true),
	}

	// Ensure DB directory exists
	if err := os.MkdirAll(cfg.DBPath, 0755); err != nil {
		log.Fatalf("Failed to create DB_PATH: %v", err)
	}

	return cfg
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int64) int64 {
	str := getEnv(key, "")
	if str == "" {
		return fallback
	}
	val, err := strconv.ParseInt(str, 10, 64)
	if err != nil {
		return fallback
	}
	return val
}

func getEnvBool(key string, fallback bool) bool {
	str := getEnv(key, "")
	if str == "" {
		return fallback
	}
	val, err := strconv.ParseBool(str)
	if err != nil {
		return fallback
	}
	return val
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	str := getEnv(key, "")
	if str == "" {
		return fallback
	}
	val, err := time.ParseDuration(str)
	if err != nil {
		return fallback
	}
	return val
}
