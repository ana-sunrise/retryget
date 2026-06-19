# retryget

Small Go CLI that retries HTTP GET requests with capped exponential backoff.
Each URL from a plain text file is fetched up to `--attempts` times; 429 and 5xx
responses are retried, everything else is reported once.

go run . urls.txt --attempts 4

Output is one line per URL with status, body line count, and attempt count.
