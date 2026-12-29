package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const maxBody = 16 * 1024 * 1024

type HTTPError struct {
	Status     int
	RetryAfter time.Duration
}

func (e *HTTPError) Error() string {
	if e.Status == 429 {
		return fmt.Sprintf("API quota exceeded (HTTP 429); retry after %s", e.RetryAfter.Round(time.Second))
	}
	return fmt.Sprintf("ADS-B API returned HTTP %d", e.Status)
}

func httpClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
}

func endpoint(base string, c Config) string {
	return fmt.Sprintf("%s/v2/point/%s/%s/%d", strings.TrimRight(base, "/"),
		strconv.FormatFloat(c.Latitude, 'f', -1, 64), strconv.FormatFloat(c.Longitude, 'f', -1, 64), c.Radius)
}

func retryAfter(raw string, now time.Time) time.Duration {
	if n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && n > 0 {
		if n > 86400*30 {
			return 30 * 24 * time.Hour
		}
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(raw); err == nil && t.After(now) {
		return min(t.Sub(now), 30*24*time.Hour)
	}
	return time.Hour
}

func fetch(ctx context.Context, client *http.Client, base string, c Config) (Envelope, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint(base, c), nil)
	if err != nil {
		return Envelope{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "FlySky/"+version)
	if c.APIKey != "" {
		req.Header.Set("x-api-key", c.APIKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return Envelope{}, fmt.Errorf("fetch aircraft data: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		e := &HTTPError{Status: resp.StatusCode}
		if resp.StatusCode == 429 || resp.StatusCode == 503 {
			e.RetryAfter = retryAfter(resp.Header.Get("Retry-After"), time.Now())
		}
		return Envelope{}, e
	}
	return decode(resp.Body)
}

func decode(r io.Reader) (Envelope, error) {
	var e Envelope
	b, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil {
		return e, fmt.Errorf("read API response: %w", err)
	}
	if len(b) > maxBody {
		return e, errors.New("API response exceeds 16 MiB")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return e, fmt.Errorf("invalid API JSON: %w", err)
	}
	raw, ok := fields["ac"]
	if !ok {
		return e, errors.New("response lacks aircraft array")
	}
	if err := json.Unmarshal(b, &e); err != nil {
		return e, fmt.Errorf("invalid aircraft response: %w", err)
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) && (e.Total == nil || *e.Total != 0) {
		return e, errors.New("null aircraft array without a zero total")
	}
	if msg := strings.TrimSpace(e.Message); msg != "" && !strings.EqualFold(msg, "No error") {
		return e, errors.New("provider response reports an error")
	}
	if e.Total != nil && *e.Total < 0 {
		return e, errors.New("negative provider total")
	}
	return e, nil
}

func readOffline(path string) (Envelope, error) {
	f, err := os.Open(path)
	if err != nil {
		return Envelope{}, err
	}
	defer f.Close()
	return decode(f)
}
