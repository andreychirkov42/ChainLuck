package config

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultRPCURL = "http://127.0.0.1:8545"
	defaultDBPath = "croupier.db"
	maxPort       = 65535
)

type Config struct {
	RPCURL string
	DBPath string
}

func Load() (Config, error) {
	rpcURL, err := loadRPCURL()
	if err != nil {
		return Config{}, err
	}
	dbPath, err := LoadDBPath()
	if err != nil {
		return Config{}, err
	}
	return Config{RPCURL: rpcURL, DBPath: dbPath}, nil
}

func LoadDBPath() (string, error) {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = defaultDBPath
	}
	if strings.TrimSpace(dbPath) != dbPath || strings.ContainsAny(dbPath, "\x00\r\n?*") ||
		strings.HasPrefix(dbPath, "file:") || dbPath == ":memory:" {
		return "", errors.New("DB_PATH должен указывать обычный файл базы")
	}
	extension := filepath.Ext(dbPath)
	if extension != ".db" && extension != ".sqlite" {
		return "", errors.New("DB_PATH должен оканчиваться на .db или .sqlite")
	}
	return dbPath, nil
}

func loadRPCURL() (string, error) {
	rpcURL := os.Getenv("RPC_URL")
	if rpcURL == "" {
		rpcURL = defaultRPCURL
	}
	if err := validateRPCURL(rpcURL); err != nil {
		return "", err
	}
	return rpcURL, nil
}

func validateRPCURL(value string) error {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Hostname() == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("RPC_URL должен быть адресом узла с http:// или https://")
	}
	if parsed.User != nil || parsed.Fragment != "" {
		return errors.New("RPC_URL не должен содержать логин, пароль или фрагмент после #")
	}
	if parsed.Port() != "" {
		port, err := strconv.Atoi(parsed.Port())
		if err != nil || port <= 0 || port > maxPort {
			return errors.New("RPC_URL содержит недопустимый порт")
		}
	}
	return nil
}
