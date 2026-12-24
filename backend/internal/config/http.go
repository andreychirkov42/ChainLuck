package config

import (
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
)

func LoadHTTPAddress() (string, error) {
	address := os.Getenv("HTTP_ADDR")
	if address == "" {
		return "127.0.0.1:8080", nil
	}
	_, port, err := net.SplitHostPort(address)
	number, parseErr := strconv.Atoi(port)
	if err != nil || parseErr != nil || number <= 0 || number > maxPort || strings.TrimSpace(address) != address || strings.ContainsAny(address, "\r\n\x00") {
		return "", errors.New("HTTP_ADDR должен содержать адрес и порт от 1 до 65535")
	}
	return address, nil
}
