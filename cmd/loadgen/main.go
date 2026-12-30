// Command loadgen generates HTTP load on a running URL shortener for profiling.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path"
	"strings"
	"time"
)

const (
	batchRequests    = 50
	batchSize        = 100
	shortenRequests  = 1000
	expandRequests   = 5000
	userURLsRequests = 500
)

type batchRequestItem struct {
	CorrelationID string `json:"correlation_id"`
	OriginalURL   string `json:"original_url"`
}

type batchResponseItem struct {
	CorrelationID string `json:"correlation_id"`
	ShortURL      string `json:"short_url"`
}

func main() {
	addr := flag.String("addr", "http://localhost:8080", "base address of the shortener")
	flag.Parse()

	client, err := newClient()
	if err != nil {
		log.Fatalf("create client: %v", err)
	}
	start := time.Now()
	if err := run(client, *addr); err != nil {
		log.Fatalf("load failed: %v", err)
	}
	log.Printf("load finished in %s", time.Since(start))
}

func newClient() (*http.Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Jar:     jar,
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

func run(client *http.Client, addr string) error {
	addr = strings.TrimRight(addr, "/")
	runID := rand.Text()
	ids, err := shortenBatches(client, addr, runID)
	if err != nil {
		return fmt.Errorf("shorten batch: %w", err)
	}
	for i := range shortenRequests {
		body := fmt.Appendf(nil, "https://example.com/%s/single/%d", runID, i)
		if _, err := do(client, http.MethodPost, addr+"/", "text/plain", body, http.StatusCreated); err != nil {
			return fmt.Errorf("shorten: %w", err)
		}
	}
	for i := range expandRequests {
		id := ids[i%len(ids)]
		if _, err := do(client, http.MethodGet, addr+"/"+id, "", nil, http.StatusTemporaryRedirect); err != nil {
			return fmt.Errorf("expand: %w", err)
		}
	}
	for range userURLsRequests {
		if _, err := do(client, http.MethodGet, addr+"/api/user/urls", "", nil, http.StatusOK); err != nil {
			return fmt.Errorf("user urls: %w", err)
		}
	}
	return nil
}

func shortenBatches(client *http.Client, addr, runID string) ([]string, error) {
	ids := make([]string, 0, batchRequests*batchSize)
	for i := range batchRequests {
		items := make([]batchRequestItem, batchSize)
		for j := range items {
			items[j] = batchRequestItem{
				CorrelationID: fmt.Sprintf("%d-%d", i, j),
				OriginalURL:   fmt.Sprintf("https://example.com/%s/batch/%d/%d", runID, i, j),
			}
		}
		body, err := json.Marshal(items)
		if err != nil {
			return nil, err
		}
		data, err := do(client, http.MethodPost, addr+"/api/shorten/batch", "application/json", body, http.StatusCreated)
		if err != nil {
			return nil, err
		}
		var results []batchResponseItem
		if err := json.Unmarshal(data, &results); err != nil {
			return nil, fmt.Errorf("decode response: %w", err)
		}
		for _, result := range results {
			id, err := shortID(result.ShortURL)
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func shortID(shortURL string) (string, error) {
	u, err := url.Parse(shortURL)
	if err != nil {
		return "", fmt.Errorf("parse short url: %w", err)
	}
	id := path.Base(u.Path)
	if id == "." || id == "/" {
		return "", fmt.Errorf("short url %q has no id", shortURL)
	}
	return id, nil
}

func do(client *http.Client, method, target, contentType string, body []byte, wantStatus int) ([]byte, error) {
	req, err := http.NewRequest(method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != wantStatus {
		return nil, fmt.Errorf("%s %s: got status %d, want %d", method, target, resp.StatusCode, wantStatus)
	}
	return data, nil
}
