package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Result captures the outcome of a single fetch.
type Result struct {
	URL        string
	Attempts   int
	StatusCode int
	Lines      int
	Preview    string
	Err        error
}

// Getter performs GET requests with capped exponential backoff.
type Getter struct {
	Client   *http.Client
	Backoff  *Backoff
	Attempts int
	Sleep    func(context.Context, time.Duration) error
}

// ErrNoURLs is returned when the input contains no usable URLs.
var ErrNoURLs = errors.New("no urls supplied")

// NewGetter builds a Getter with a bounded default client.
func NewGetter(attempts int, b *Backoff) *Getter {
	if attempts < 1 {
		attempts = 1
	}
	if b == nil {
		b = NewBackoff(0, 0, 0, 1)
	}
	return &Getter{
		Client:   &http.Client{Timeout: 10 * time.Second},
		Backoff:  b,
		Attempts: attempts,
		Sleep:    sleepCtx,
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Retryable reports whether a status code should be retried.
func Retryable(code int) bool {
	if code == http.StatusTooManyRequests {
		return true
	}
	return code >= 500 && code <= 599
}

// ReadURLs scans r line by line, skipping blanks and comment lines.
func ReadURLs(r io.Reader) ([]string, error) {
	var urls []string
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !strings.HasPrefix(line, "http://") && !strings.HasPrefix(line, "https://") {
			return nil, fmt.Errorf("unsupported url %q", line)
		}
		urls = append(urls, line)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(urls) == 0 {
		return nil, ErrNoURLs
	}
	return urls, nil
}

// Fetch GETs url, retrying transient failures up to g.Attempts times.
func (g *Getter) Fetch(ctx context.Context, url string) Result {
	res := Result{URL: url}
	var lastErr error
	for attempt := 1; attempt <= g.Attempts; attempt++ {
		res.Attempts = attempt
		status, lines, preview, err := g.once(ctx, url)
		res.StatusCode = status
		if err == nil && !Retryable(status) {
			res.Lines = lines
			res.Preview = preview
			return res
		}
		if err == nil {
			lastErr = fmt.Errorf("status %d", status)
		} else {
			lastErr = err
		}
		if attempt == g.Attempts {
			break
		}
		if err := g.Sleep(ctx, g.Backoff.Delay(attempt)); err != nil {
			lastErr = err
			break
		}
	}
	res.Err = lastErr
	return res
}

func (g *Getter) once(ctx context.Context, url string) (int, int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, "", err
	}
	req.Header.Set("User-Agent", "retryget/1.0")
	resp, err := g.Client.Do(req)
	if err != nil {
		return 0, 0, "", err
	}
	defer resp.Body.Close()
	if Retryable(resp.StatusCode) {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, 0, "", nil
	}
	lines, preview := scanBody(resp.Body, 5)
	return resp.StatusCode, lines, preview, nil
}

func scanBody(r io.Reader, previewLimit int) (int, string) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	var preview []string
	total := 0
	for sc.Scan() {
		total++
		if len(preview) < previewLimit {
			preview = append(preview, strings.TrimSpace(sc.Text()))
		}
	}
	return total, strings.Join(preview, " | ")
}
