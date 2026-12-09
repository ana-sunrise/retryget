package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func noSleep(context.Context, time.Duration) error { return nil }

func TestReadURLsSkipsBlankAndComments(t *testing.T) {
	in := "# targets\n\nhttps://a.test/x\n  https://b.test/y  \n"
	urls, err := ReadURLs(strings.NewReader(in))
	if err != nil {
		t.Fatalf("read urls: %v", err)
	}
	if len(urls) != 2 || urls[0] != "https://a.test/x" || urls[1] != "https://b.test/y" {
		t.Fatalf("unexpected urls: %#v", urls)
	}
}

func TestReadURLsRejectsBadScheme(t *testing.T) {
	if _, err := ReadURLs(strings.NewReader("ftp://a.test/x\n")); err == nil {
		t.Fatal("expected error for ftp url")
	}
}

func TestReadURLsEmpty(t *testing.T) {
	if _, err := ReadURLs(strings.NewReader("# nothing\n")); err != ErrNoURLs {
		t.Fatalf("want ErrNoURLs, got %v", err)
	}
}

func TestFetchRetriesThenSucceeds(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("alpha\nbeta\n"))
	}))
	defer srv.Close()

	g := NewGetter(4, NewBackoff(time.Millisecond, time.Millisecond, 0, 1))
	g.Sleep = noSleep
	res := g.Fetch(context.Background(), srv.URL)
	if res.Err != nil {
		t.Fatalf("fetch: %v", res.Err)
	}
	if res.Attempts != 3 || res.StatusCode != http.StatusOK || res.Lines != 2 {
		t.Fatalf("unexpected result: %#v", res)
	}
	if !strings.Contains(res.Preview, "alpha") {
		t.Fatalf("preview missing body: %q", res.Preview)
	}
}

func TestFetchGivesUp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	g := NewGetter(3, NewBackoff(time.Millisecond, time.Millisecond, 0, 2))
	g.Sleep = noSleep
	res := g.Fetch(context.Background(), srv.URL)
	if res.Err == nil || res.Attempts != 3 {
		t.Fatalf("expected failure after 3 attempts: %#v", res)
	}
}

func TestFetchStopsOnClientError(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	g := NewGetter(5, NewBackoff(time.Millisecond, time.Millisecond, 0, 3))
	g.Sleep = noSleep
	res := g.Fetch(context.Background(), srv.URL)
	if res.Err != nil || hits != 1 {
		t.Fatalf("404 should not retry: %#v hits=%d", res, hits)
	}
}

func TestFetchContextCanceled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := NewGetter(3, NewBackoff(time.Millisecond, time.Millisecond, 0, 4))
	g.Sleep = noSleep
	res := g.Fetch(ctx, srv.URL)
	if res.Err == nil {
		t.Fatalf("expected canceled error: %#v", res)
	}
}

func TestRetryable(t *testing.T) {
	cases := map[int]bool{429: true, 500: true, 503: true, 404: false, 200: false}
	for code, want := range cases {
		if got := Retryable(code); got != want {
			t.Errorf("Retryable(%d)=%v want %v", code, got, want)
		}
	}
}
