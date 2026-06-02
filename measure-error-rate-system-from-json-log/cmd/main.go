package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

type Log struct {
	Timestamp    string `json:"timestamp"`
	Level   string `json:"level"`
	Method  string `json:"method"`
	Path	string `json:"path"`
	Status  int    `json:"status"`
	Latency int    `json:"latency_ms"`
}

type Stats struct {
	TotalLogs   int
	ErrorLogs   int
	StatusCount map[string]int
	LatencySum  int
	PathCount   map[string]int
}

func NewStats() *Stats {
	return &Stats{
		StatusCount: make(map[string]int),
		PathCount:   make(map[string]int),
	}
}

func (s *Stats) AddLog(log Log) {
	s.TotalLogs++
	if log.Status >= 500 {
		s.ErrorLogs++
	}
	s.StatusCount[fmt.Sprintf("%dxx", log.Status/100)]++
	s.LatencySum += log.Latency
	s.PathCount[log.Path]++
}

func (s *Stats) AvgLatency() float64 {
	if s.TotalLogs == 0 {
		return 0
	}
	return float64(s.LatencySum) / float64(s.TotalLogs)
}

func (s *Stats) ErrorRate() float64 {
	if s.TotalLogs == 0 {
		return 0
	}
	return float64(s.ErrorLogs) / float64(s.TotalLogs)
}

func (s *Stats) MostFrequentPath() string {
	var mostFrequentPath string
	var maxCount int
	for path, count := range s.PathCount {
		if count > maxCount {
			maxCount = count
			mostFrequentPath = path
		}
	}
	return mostFrequentPath
}

type Result struct {
	TotalLogs   int            `json:"total_logs"`
	StatusCount map[string]int     `json:"status_count"`
	ErrorRate   float64        `json:"error_rate"`
	AvgLatency  float64        `json:"avg_latency_ms"`
	MostFrequentPath   string         `json:"most_frequent_path"`
}

func NewResult(stats *Stats) *Result {
	return &Result{
		TotalLogs:   stats.TotalLogs,
		StatusCount: stats.StatusCount,
		ErrorRate:   stats.ErrorRate(),
		AvgLatency:  stats.AvgLatency(),
		MostFrequentPath:   stats.MostFrequentPath(),
	}
}

func main() {
	if err := Run(); err != nil {
		panic(err)
	}
}

func Run() error {

	level := flag.String("level", "", "Log level to filter (e.g., INFO, ERROR)")
	isJsonOutput := flag.Bool("json", false, "a boolean flag to output results in JSON format")
	flag.Parse()

	if flag.NArg() < 1 {
		return fmt.Errorf("usage: %s [options] <logfile>", os.Args[0])
	}
	path := flag.Arg(0)

	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()

	scanner := bufio.NewScanner(in)
	var output io.Writer = os.Stdout
	if *isJsonOutput {
		f, err := os.Create("result.json")
		if err != nil {
			return err
		}
		defer f.Close()
		output = f
	}

	stats := NewStats()

	for scanner.Scan() {
		line := scanner.Text()
		dec := json.NewDecoder(strings.NewReader(line))
		var log Log
		if err := dec.Decode(&log); err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing log line: %v\n", err)
			continue
		}
		if *level != "" && log.Level != *level {
			continue
		}
		stats.AddLog(log)
	}
	if err := scanner.Err(); err != nil {
		return err
	}

	result := NewResult(stats)

	if *isJsonOutput {
		return outputResultJSON(result, output)
	} 

	outputResultText(result, output)

	return nil
}

func outputResultText(result *Result, w io.Writer) {
	fmt.Fprintf(w, "Total requests: %d\n", result.TotalLogs)
	for status, count := range result.StatusCount {
		fmt.Fprintf(w, "%s: %d\n", status, count)
	}
	fmt.Fprintf(w, "Error rate: %.2f%%\n", result.ErrorRate*100)
	fmt.Fprintf(w, "Average latency: %.2f ms\n", result.AvgLatency)
	fmt.Fprintf(w, "Most frequent path: %s\n", result.MostFrequentPath)
}

func outputResultJSON(result *Result, w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(result)
}
