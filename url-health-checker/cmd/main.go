package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

const MAX_TIMEOUT = 60
type Result struct {
	url 	  string
	statusCode int
	status   string
	responseTime int
}

func NewResult(url string, statusCode int, responseTime int) *Result {
	status := "OK"
	if statusCode >= 400 {
		status = "FAIL"
	}
	return &Result{
		url: url,
		statusCode: statusCode,
		status: status,
		responseTime: responseTime,
	}
}

func (r *Result) URL() string {
	return r.url
}

func (r *Result) StatusCode() int {
	return r.statusCode
}

func (r *Result) ResponseTime() int {
	return r.responseTime
}

func (r *Result) Status() string {
	return r.status
}

func main() {
	to := flag.Int("timeout", MAX_TIMEOUT, "timeout in seconds")
	method := flag.String("method", "GET", "HTTP method to use")
	flag.Parse()
	
	urls := flag.Args()
	if len(urls) == 0 {
		fmt.Println("Please provide at least one URL to check")
		os.Exit(1)
	}

	fmt.Printf("Checking URLs with timeout: %d seconds and method: %s\n", *to, *method)

	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()

	ctx := context.Background()
	for _, url := range urls {
		r, err := checkURL(ctx, url, *method)
		if err != nil {
			os.Stderr.WriteString(fmt.Sprintf("Error checking URL %s: %v\n", url, err))
			os.Exit(1)
		}
		fmt.Fprintf(w, "%s %d %s %dms\n", r.URL(), r.StatusCode(), r.Status(), r.ResponseTime())
	}
}

func checkURL(ctx context.Context, url string, method string) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(MAX_TIMEOUT)*time.Second)
	defer cancel()

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, fmt.Errorf("Error creating request for URL %s: %v\n", url, err)
	}
	resp, err := http.DefaultClient.Do(req)
	elapsed := time.Since(start).Milliseconds()
	if err != nil {
		return nil, fmt.Errorf("Error checking URL %s: %v\n", url, err)
	}
	defer resp.Body.Close()

	return NewResult(url, resp.StatusCode, int(elapsed)), nil
}
