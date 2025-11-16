package main

import (
	"context"
	"net/http"
	"time"
)

// checkLink делает простой HTTP-запрос и возвращает статус.
func checkLink(ctx context.Context, url string) Link {
	// Небольшой дефолтный таймаут, чтобы не висеть вечно.
	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Link{
			URL:           url,
			Status:        StatusFailed,
			LastCheckedAt: time.Now(),
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return Link{
			URL:           url,
			Status:        StatusFailed,
			LastCheckedAt: time.Now(),
		}
	}
	defer resp.Body.Close()

	status := StatusFailed
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		status = StatusAvailable
	}

	return Link{
		URL:           url,
		Status:        status,
		LastCheckedAt: time.Now(),
	}
}
