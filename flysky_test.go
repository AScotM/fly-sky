package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

func cfg(t *testing.T, args ...string) Config {
	t.Helper()
	c, err := parseConfig(args, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func sample(t *testing.T) Envelope {
	t.Helper()
	e, err := readOffline("testdata/sample.json")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestConfig(t *testing.T) {
	t.Setenv("FLYSKY_API_KEY", "")
	c := cfg(t)
	if c.Radius != 100 || c.Interval != 5*time.Minute || c.Latitude != 54.6872 {
		t.Fatalf("defaults: %+v", c)
	}
	for _, args := range [][]string{{"--lat", "NaN"}, {"--lon", "181"}, {"--radius", "251"}, {"--watch", "--interval", "1m"}, {"--ground", "--airborne"}, {"--ground", "--min-alt", "1"}, {"--watch", "--input", "test.json"}, {"--sort", "bad"}, {"--samples", "1"}, {"--min-alt", "300", "--max-alt", "200"}} {
		if _, err := parseConfig(args, io.Discard); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	t.Setenv("FLYSKY_API_KEY", "test")
	cfg(t, "--watch", "--interval", "1m")
}

func TestGeography(t *testing.T) {
	d, b := distanceBearing(0, 0, 0, 1)
	if math.Abs(d-60.04) > .1 || b == nil || math.Abs(*b-90) > 1e-8 {
		t.Fatalf("%f %v", d, b)
	}
	d, b = distanceBearing(54.6872, 25.2797, 54.6872, 25.2797)
	if d != 0 || b != nil {
		t.Fatal("same-point bearing")
	}
	d, b = distanceBearing(0, 179.5, 0, -179.5)
	if math.Abs(d-60.04) > .1 || b == nil || math.Abs(*b-90) > 1e-8 {
		t.Fatal("dateline calculation")
	}
}

func TestAnalysis(t *testing.T) {
	c := cfg(t, "--input", "testdata/sample.json")
	r, set := analyze(sample(t), c, time.Now(), nil)
	if r.Selection.Matched != 4 || len(set) != 4 || r.Selection.StalePosition != 1 || r.Selection.InvalidPosition != 1 || r.Selection.OutsideRadius != 1 || r.Selection.Duplicates != 1 {
		t.Fatalf("unexpected selection: %+v", r.Selection)
	}
	if r.Statistics.Airborne != 2 || r.Statistics.Ground != 1 || r.Statistics.UnknownState != 1 {
		t.Fatalf("stats %+v", r.Statistics)
	}
	if r.Statistics.MeanAltitudeFeet == nil || *r.Statistics.MeanAltitudeFeet != 18250 {
		t.Fatal("altitude average")
	}
	if r.Statistics.SpeedSamples != 3 || r.Statistics.MeanSpeedKnots == nil || math.Abs(*r.Statistics.MeanSpeedKnots-175.8333) > .001 {
		t.Fatal("speed average")
	}
	if r.Statistics.UnknownPositionAge != 1 || r.Statistics.Climbing != 1 || r.Statistics.Descending != 1 {
		t.Fatal("quality stats")
	}
	if r.Aircraft[0].ICAO != "aaaa02" || r.Aircraft[0].State != "ground" || r.Aircraft[0].AltitudeFeet != nil {
		t.Fatal("distance sort or ground status")
	}
	if r.ProviderTime == nil || r.ProviderTime.UnixMilli() != 1798536000000 {
		t.Fatal("timestamp conversion")
	}
}

func TestFiltersAndLimit(t *testing.T) {
	e := sample(t)
	c := cfg(t, "--airborne", "--min-alt", "1000", "--sort", "altitude", "--limit", "1")
	r, set := analyze(e, c, time.Now(), nil)
	if len(r.Aircraft) != 1 || len(set) != 2 || r.Statistics.Aircraft != 2 || r.Aircraft[0].Callsign != "TEST01" {
		t.Fatal("limit must not affect statistics")
	}
	c = cfg(t, "--ground")
	r, _ = analyze(e, c, time.Now(), nil)
	if r.Statistics.Aircraft != 1 || r.Aircraft[0].State != "ground" {
		t.Fatal("ground filter")
	}
	c = cfg(t, "--callsign", "test0", "--type", "c17")
	r, _ = analyze(e, c, time.Now(), nil)
	if len(r.Aircraft) != 1 || r.Aircraft[0].Type != "C172" {
		t.Fatal("prefix filters")
	}
	c = cfg(t, "--max-age", "0")
	r, _ = analyze(e, c, time.Now(), nil)
	if r.Selection.Matched != 5 || r.Selection.StalePosition != 0 {
		t.Fatal("age filter disable")
	}
}

func TestChanges(t *testing.T) {
	c := compareSets(map[string]struct{}{"a": {}, "b": {}}, map[string]struct{}{"b": {}, "c": {}})
	if *c != (Changes{NewlyObserved: 1, NoLongerObserved: 1, Continuing: 1}) {
		t.Fatal(c)
	}
}

func TestDecode(t *testing.T) {
	for _, s := range []string{"not json", `{"total":1}`, `{"ac":null,"total":1}`, `{"ac":[],"msg":"error"}`, `{"ac":[],"total":-1}`, `{"ac":[]} {}`} {
		if _, err := decode(strings.NewReader(s)); err == nil {
			t.Fatal("accepted", s)
		}
	}
	for _, s := range []string{`{"ac":[],"total":0}`, `{"ac":null,"total":0}`, `{"ac":[{"alt_baro":"ground"}]}`, `{"ac":[{"alt_baro":null}]}`} {
		if _, err := decode(strings.NewReader(s)); err != nil {
			t.Fatal(err)
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func TestFetch(t *testing.T) {
	t.Setenv("FLYSKY_API_KEY", "secret")
	c := cfg(t)
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Path != "/v2/point/54.6872/25.2797/100" || r.Header.Get("x-api-key") != "secret" {
			t.Fatal("invalid request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ac":[],"total":0}`)), Header: make(http.Header)}, nil
	})}
	if _, err := fetch(context.Background(), client, "https://example.test", c); err != nil {
		t.Fatal(err)
	}
	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader("quota")), Header: http.Header{"Retry-After": []string{"1800"}}}, nil
	})
	_, err := fetch(context.Background(), client, "https://example.test", c)
	var h *HTTPError
	if !errors.As(err, &h) || h.RetryAfter != 30*time.Minute {
		t.Fatal("rate limit handling", err)
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	if retryAfter("600", now) != 10*time.Minute {
		t.Fatal("seconds")
	}
	if retryAfter(now.Add(2*time.Hour).Format(http.TimeFormat), now) != 2*time.Hour {
		t.Fatal("HTTP date")
	}
	if retryAfter("", now) != time.Hour {
		t.Fatal("fallback")
	}
}

func TestOfflineCLI(t *testing.T) {
	var out, stderr bytes.Buffer
	ctx := context.Background()
	if err := run(ctx, []string{"--input", "testdata/sample.json", "--json", "--limit", "2"}, &out, &stderr, "https://example.test"); err != nil {
		t.Fatal(err)
	}
	var r Report
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.Mode != "offline" || len(r.Aircraft) != 2 || r.Statistics.Aircraft != 4 {
		t.Fatal("invalid report")
	}
	out.Reset()
	if err := run(ctx, []string{"--input", "testdata/sample.json", "--no-color"}, &out, &stderr, "https://example.test"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "FLY SKY") || !strings.Contains(out.String(), "GND") {
		t.Fatal("terminal report missing content")
	}
}
