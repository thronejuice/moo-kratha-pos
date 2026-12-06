package main

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"
)

// probe calls the local liveness endpoint and returns a process exit code.
func probe() int {
	port := 8081
	if v := os.Getenv("API_PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p <= 0 || p > 65535 {
			return 1
		}
		port = p
	}
	client := http.Client{Timeout: 2 * time.Second}
	// Host is fixed to loopback and port is a validated integer, so this cannot reach other hosts.
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/v1/health", port)) //nolint:gosec // loopback only
	if err != nil {
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
