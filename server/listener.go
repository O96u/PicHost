package main

import (
	"errors"
	"strings"
)

// Preserve the historical dual-stack listener unless explicitly configured.
func listenNetwork(raw string) (string, error) {
	switch strings.TrimSpace(raw) {
	case "", "tcp":
		return "tcp", nil
	case "tcp4":
		return "tcp4", nil
	case "tcp6":
		return "tcp6", nil
	default:
		return "", errors.New("PICHOST_LISTEN_NETWORK must be tcp, tcp4 or tcp6")
	}
}
