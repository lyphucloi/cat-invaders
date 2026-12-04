package gameapi_test

import (
	"net/http"
	"os"
	"testing"
	"time"
)

func TestGameAPIHealth(t *testing.T) {
	baseURL := os.Getenv("GAME_API_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}

	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	resp, err := client.Get(baseURL + "/healthz")
	if err != nil {
		t.Fatalf("Game API is not reachable: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf(
			"Unexpected health status: got %d, want %d",
			resp.StatusCode,
			http.StatusOK,
		)
	}

	t.Logf("Game API is healthy: %s", baseURL)
}
