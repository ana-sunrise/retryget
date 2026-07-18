package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "retryget:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("retryget", flag.ContinueOnError)
	fs.SetOutput(out)
	attempts := fs.Int("attempts", 3, "max attempts per url")
	base := fs.Duration("base", 200*time.Millisecond, "initial backoff")
	maxDelay := fs.Duration("max", 5*time.Second, "backoff cap")
	timeout := fs.Duration("timeout", 30*time.Second, "overall deadline")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("usage: retryget urls.txt --attempts 4")
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer f.Close()
	urls, err := ReadURLs(f)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	g := NewGetter(*attempts, NewBackoff(*base, *maxDelay, 0.2, time.Now().UnixNano()))
	failures := 0
	for _, u := range urls {
		res := g.Fetch(ctx, u)
		if res.Err != nil {
			failures++
			fmt.Fprintf(out, "FAIL %s attempts=%d err=%v\n", res.URL, res.Attempts, res.Err)
			continue
		}
		fmt.Fprintf(out, "OK   %s status=%d lines=%d attempts=%d preview=%q\n", res.URL, res.StatusCode, res.Lines, res.Attempts, res.Preview)
	}
	if failures > 0 {
		return fmt.Errorf("%d of %d urls failed", failures, len(urls))
	}
	return nil
}
