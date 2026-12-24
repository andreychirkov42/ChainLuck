package config

import (
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
)

func LoadFrontendOrigin() (string, error) {
	value := os.Getenv("FRONTEND_ORIGIN")
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.ForceQuery ||
		strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\x00,") {
		return "", errors.New("FRONTEND_ORIGIN должен быть одним http(s) origin без пути и параметров")
	}
	if parsed.Port() != "" {
		port, err := strconv.Atoi(parsed.Port())
		if err != nil || port < 1 || port > maxPort {
			return "", errors.New("FRONTEND_ORIGIN содержит неверный порт")
		}
	}
	return value, nil
}
