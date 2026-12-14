# GoFlux Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed
- Massive performance optimization pass (see docs/PERFORMANCE.md): hybrid float64/big `decimal.Decimal` (zero-allocation fast path with exact big.Float fallback), rolling-window/deque indicator implementations (SMA, EMA/MMA/RMA, RSI, MACD, Bollinger, ATR, Stochastic, Donchian, VWAP, Variance, Vortex, Williams %R, Ichimoku, and more are now O(1) amortized per bar on sequential scans), iterative recursive smoothers replacing the capped 10k recursive cache that turned quadratic on long series, incremental cross rules, prefix-sum VWAP, backtester metrics views built only when analyzers are registered, and CSV loader record reuse. Sequential-scan workloads improve 10×–170,000× depending on indicator, with identical results and near-zero allocations; regression benchmarks added under `BenchmarkWorkload*Scan`, `BenchmarkBacktest*Scan`, and `BenchmarkDecimal*`.
- Second optimization pass (parallel workstreams): rolling conversions for Ultimate Oscillator, Money Flow Index, Chaikin Money Flow, and Linear Regression; Monte Carlo simulations without per-run trade copies (same-seed results unchanged); quickselect-based VaR/CVaR; fused performance-metrics passes; fetch-once candlestick detection; fast RFC3339 parsing and CSV scanning in the loader (quoted/large inputs delegate to `encoding/csv` streaming); incremental trailing-stop, drawdown/max-loss, and divergence rule state; ring-buffer `GenericSMA` and streaming indicators; shared-subindicator Bollinger bands (`NewBollingerBandsIndicator`).
- Concurrency hardening: Aroon, OBV, Accumulation/Distribution, ADX, SuperTrend, ParabolicSAR, Hull, Klinger, Pivot Points, MAMA/FAMA, VIDYA, DEMA/TEMA, and streaming indicators now guard mutable state; concurrent calls match sequential results under `-race`.
- Dependencies updated: testify v1.11.1 → v1.12.1 (yaml provider moved to `go.yaml.in/yaml/v3`; `go` directive stays 1.21), TypeScript ^5.7 → ^7.0, Wrangler ^4.124 → ^4.173, workers-types and pnpm 11.5 → 12.29 (new `pnpm-workspace.yaml` build allowlist), all GitHub Actions to latest majors, Go versions in CI to 1.27.5 (matrix adds 1.27), dependabot now covers npm. Testify removed from `pkg/testutils` (now test-only).

### Fixed
- `decimal.Decimal`: `Div(±Inf, ±Inf)` no longer manufactures a NaN decimal (panics like `big.Float`); rounding operations on ±Inf are representation-independent; fast-path rounding no longer yields `"-0"`.
- Aroon indicators returned impossible values (>100) under non-sequential access; the cached extremum is now reused only for consecutive indices.
- `MAMAIndicator.Calculate` with a negative index returned ZERO instead of panicking.
- `pkg/trading/test.go` renamed to `rule_test.go` — its five test functions now actually run.
- `CalculateMaximumDrawdown` loop restructured (gosec G602 false positive after the existing empty-check).

## [0.0.8] - 2026-08-21

### Added
- Forked from [techan](https://github.com/sdcoffey/techan) by sdcoffey
- GitHub Actions CI/CD pipelines
- golangci-lint configuration
- Comprehensive documentation updates
- CONTRIBUTING.md guidelines
- Issue and PR templates
- Compatibility shims for the historical database scaffolds
- Reproducible telemetry-worker dependency lockfile and authenticated payload storage

### Changed
- Updated Go version baseline and dependencies
- Updated all dependencies to latest versions
- Renamed package from `techan` to `goflux`
- Modernized Makefile
- Corrected decimal rounding, true range/ATR initialization, drawdown ordering, and flat-market RSI behavior
- Hardened loaders, time-period parsing, telemetry lifecycle, partial fills, short backtests, and optimizer validation
- Incrementally tracked marked equity during backtests to reduce avoidable recalculation
- Upgraded telemetry worker tooling and its transitive security fixes

### Fixed
- Restored assignable legacy root-facade factories and zero-value safety for core trading objects
- Replaced flaky hosted-runner wall-time performance comparisons with CodSpeed simulation mode
- Corrected reference-value tolerance checks and zero-reference handling

### Removed
- Travis CI configuration (replaced with GitHub Actions)

---

## Pre-GoFlux History (techan)

> Below are the releases from the original [techan](https://github.com/sdcoffey/techan) project before it became GoFlux.

### 0.12.1 – 0.1.0
- **0.12.1**: Fixed EMA window calculation (thanks @danhenke & @joelnordell)  
- **0.12.0**: Added MaximumValue, MinimumValue and MaximumDrawdown indicators  
- **0.11.0**: Added BollingerUpperBand & BollingerLowerBand indicators (thanks @shkim)  
- **0.10.0**: Added TimePeriod#In and TimePeriod#UTC helpers for time-zone handling  
- **0.9.0**: Added Aroon indicator; deprecated Parse in favour of ParseTimePeriod  
- **0.8.0**: Added MMA, Gain & Loss indicators; fixed RSI bug (#13)  
- **0.7.1**: Fixed trend-line low-index OOB error  
- **0.7.0**: Added Trendline indicator; updated big to v0.4.1  
- **0.6.1**: Fixed TotalProfitAnalysis short-position bug (#10)  
- **0.6.0**: **BREAKING** – StdDev & Variance indicators now follow NewXIndicator pattern; migrated to Go modules  
- **0.5.0**: Added StandardDeviation & Variance indicators  
- **0.4.0**: Added DerivativeIndicator  
- **0.3.0**: Renamed talib4g → techan  
- **0.2.0**: Removed NewOrder constructors; added tests & godoc  
- **0.1.1**: Documentation updates  
- **0.1.0**: Initial talib4g release with basic indicators, time-series, strategies, entry & exit rules
