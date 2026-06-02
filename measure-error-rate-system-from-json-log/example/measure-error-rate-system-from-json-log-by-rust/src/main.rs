use clap::Parser;
use serde::{Deserialize, Serialize};
use std::collections::{BTreeMap, HashMap};
use std::fs::File;
use std::io::{self, BufRead, BufReader, Write};
use std::path::PathBuf;

#[derive(Parser, Debug)]
struct Args {
    #[arg(value_name = "LOGFILE")]
    logfile: PathBuf,

    #[arg(long)]
    level: Option<String>,

    #[arg(long)]
    json: bool,

    #[arg(long)]
    out: Option<PathBuf>,
}

#[derive(Debug, Deserialize)]
struct Log {
    #[allow(dead_code)]
    timestamp: String,
    level: String,
    #[allow(dead_code)]
    method: String,
    path: String,
    status: i32,
    latency_ms: i64,
}

#[derive(Debug)]
struct Stats {
    total_logs: u64,
    error_logs: u64,
    invalid_lines: u64,
    status_count: BTreeMap<String, u64>,
    latency_sum: i64,
    path_count: HashMap<String, u64>,
}

impl Stats {
    fn new() -> Self {
        let mut status_count = BTreeMap::new();
        status_count.insert("2xx".to_string(), 0);
        status_count.insert("3xx".to_string(), 0);
        status_count.insert("4xx".to_string(), 0);
        status_count.insert("5xx".to_string(), 0);

        Self {
            total_logs: 0,
            error_logs: 0,
            invalid_lines: 0,
            status_count,
            latency_sum: 0,
            path_count: HashMap::new(),
        }
    }

    fn add_log(&mut self, log: &Log) {
        self.total_logs += 1;

        if log.status >= 500 {
            self.error_logs += 1;
        }

        let status_key = format!("{}xx", log.status / 100);
        *self.status_count.entry(status_key).or_insert(0) += 1;

        self.latency_sum += log.latency_ms;

        *self.path_count.entry(log.path.clone()).or_insert(0) += 1;
    }

    fn avg_latency(&self) -> f64 {
        if self.total_logs == 0 {
            return 0.0;
        }

        self.latency_sum as f64 / self.total_logs as f64
    }

    fn error_rate(&self) -> f64 {
        if self.total_logs == 0 {
            return 0.0;
        }

        self.error_logs as f64 / self.total_logs as f64
    }

    fn most_frequent_path(&self) -> String {
        self.path_count
            .iter()
            .max_by(|(path_a, count_a), (path_b, count_b)| {
                count_a.cmp(count_b).then_with(|| path_b.cmp(path_a))
            })
            .map(|(path, _)| path.clone())
            .unwrap_or_default()
    }
}

#[derive(Debug, Serialize)]
struct ResultSummary {
    total_logs: u64,
    status_count: BTreeMap<String, u64>,
    error_rate_ratio: f64,
    avg_latency_ms: f64,
    most_frequent_path: String,
    invalid_lines: u64,
}

impl From<&Stats> for ResultSummary {
    fn from(stats: &Stats) -> Self {
        Self {
            total_logs: stats.total_logs,
            status_count: stats.status_count.clone(),
            error_rate_ratio: stats.error_rate(),
            avg_latency_ms: stats.avg_latency(),
            most_frequent_path: stats.most_frequent_path(),
            invalid_lines: stats.invalid_lines,
        }
    }
}

fn main() {
    if let Err(err) = run() {
        eprintln!("{err}");
        std::process::exit(1);
    }
}

fn run() -> Result<(), Box<dyn std::error::Error>> {
    let args = Args::parse();

    let file = File::open(&args.logfile)?;
    let reader = BufReader::new(file);

    let stats = analyze_logs(reader, args.level.as_deref())?;
    let result = ResultSummary::from(&stats);

    if let Some(out_path) = args.out {
        let file = File::create(out_path)?;

        if args.json {
            write_result_json(&result, file)?;
        } else {
            write_result_text(&result, file)?;
        }

        return Ok(());
    }

    let stdout = io::stdout();
    let handle = stdout.lock();

    if args.json {
        write_result_json(&result, handle)?;
    } else {
        write_result_text(&result, handle)?;
    }

    Ok(())
}

fn analyze_logs<R: BufRead>(reader: R, level_filter: Option<&str>) -> io::Result<Stats> {
    let mut stats = Stats::new();

    for line in reader.lines() {
        let line = line?;

        let log: Log = match serde_json::from_str(&line) {
            Ok(log) => log,
            Err(err) => {
                stats.invalid_lines += 1;
                eprintln!("Error parsing log line: {err}");
                continue;
            }
        };

        if let Err(err) = validate_log(&log) {
            stats.invalid_lines += 1;
            eprintln!("Invalid log line: {err}");
            continue;
        }

        if let Some(level) = level_filter {
            if log.level != level {
                continue;
            }
        }

        stats.add_log(&log);
    }

    Ok(stats)
}

fn validate_log(log: &Log) -> Result<(), String> {
    if !(100..=599).contains(&log.status) {
        return Err(format!("invalid status: {}", log.status));
    }

    if log.latency_ms < 0 {
        return Err(format!("invalid latency_ms: {}", log.latency_ms));
    }

    if log.path.is_empty() {
        return Err("path is empty".to_string());
    }

    Ok(())
}

fn write_result_text<W: Write>(result: &ResultSummary, mut w: W) -> io::Result<()> {
    writeln!(w, "Total requests: {}", result.total_logs)?;

    for status in ["2xx", "3xx", "4xx", "5xx"] {
        let count = result.status_count.get(status).unwrap_or(&0);
        writeln!(w, "{status}: {count}")?;
    }

    writeln!(w, "Error rate: {:.2}%", result.error_rate_ratio * 100.0)?;
    writeln!(w, "Average latency: {:.2} ms", result.avg_latency_ms)?;
    writeln!(w, "Most frequent path: {}", result.most_frequent_path)?;
    writeln!(w, "Invalid lines: {}", result.invalid_lines)?;

    Ok(())
}

fn write_result_json<W: Write>(result: &ResultSummary, mut w: W) -> io::Result<()> {
    serde_json::to_writer_pretty(&mut w, result)
        .map_err(|err| io::Error::new(io::ErrorKind::Other, err))?;

    writeln!(w)?;

    Ok(())
}
