package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr, apiBase); err != nil {
		fmt.Fprintln(os.Stderr, "flysky:", clean(err.Error()))
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, errOut io.Writer, base string) error {
	c, err := parseConfig(args, errOut)
	if err != nil {
		return err
	}
	if c.Help {
		return nil
	}
	if c.Version {
		_, err := fmt.Fprintf(out, "Fly Sky %s\n", version)
		return err
	}
	client := httpClient(c.Timeout)
	defer client.CloseIdleConnections()
	encoder := json.NewEncoder(out)
	if !c.Watch {
		encoder.SetIndent("", "  ")
	}
	var previous map[string]struct{}
	failures := 0
	for attempt := 1; ; attempt++ {
		if ctx.Err() != nil {
			return nil
		}
		var e Envelope
		if c.Input != "" {
			e, err = readOffline(c.Input)
		} else {
			e, err = fetch(ctx, client, base, c)
		}
		delay := c.Interval
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if !c.Watch {
				return err
			}
			var status *HTTPError
			if errors.As(err, &status) && status.Status >= 400 && status.Status < 500 && status.Status != 429 {
				return err
			}
			failures++
			if failures > 1 {
				delay = max(delay, min(time.Duration(1<<min(failures-1, 5))*c.Interval, 24*time.Hour))
			}
			if status != nil && status.RetryAfter > delay {
				delay = status.RetryAfter
			}
			fmt.Fprintf(errOut, "flysky: %s; next attempt in %s\n", clean(err.Error()), delay)
			if c.MaxSamples > 0 && attempt >= c.MaxSamples {
				return err
			}
		} else {
			failures = 0
			r, current := analyze(e, c, time.Now(), previous)
			if c.JSON {
				err = encoder.Encode(r)
			} else {
				err = render(out, r, c)
			}
			if err != nil {
				return err
			}
			previous = current
		}
		if !c.Watch || (c.MaxSamples > 0 && attempt >= c.MaxSamples) {
			return nil
		}
		if !sleep(ctx, delay) {
			return nil
		}
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
