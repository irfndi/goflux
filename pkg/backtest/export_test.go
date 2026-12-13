package backtest

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/metrics"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sampleResult() BacktestResult {
	return BacktestResult{
		TotalTrades:          2,
		WinningTrades:        1,
		LosingTrades:         1,
		WinRate:              decimal.New(0.5),
		TotalProfit:          decimal.New(100),
		TotalLoss:            decimal.New(-50),
		NetProfit:            decimal.New(50),
		GrossProfit:          decimal.New(100),
		GrossLoss:            decimal.New(-50),
		ProfitFactor:         decimal.New(2),
		AverageWin:           decimal.New(100),
		AverageLoss:          decimal.New(-50),
		AverageTrade:         decimal.New(25),
		MaxConsecutiveWins:   1,
		MaxConsecutiveLosses: 1,
		MaxDrawdown:          decimal.New(20),
		MaxDrawdownPercent:   decimal.New(0.02),
		RecoveryFactor:       decimal.New(2.5),
		RiskRewardRatio:      decimal.New(2),
		CalmarRatio:          decimal.New(1.5),
		SortinoRatio:         decimal.New(1.2),
		SharpeRatio:          decimal.New(1.1),
		CAGR:                 decimal.New(0.15),
		FinalEquity:          decimal.New(1050),
		InitialCapital:       decimal.New(1000),
		Trades: []Trade{
			{
				EntryTime:     0,
				EntryPrice:    decimal.New(100),
				ExitTime:      5,
				ExitPrice:     decimal.New(110),
				Direction:     "long",
				Quantity:      decimal.New(1),
				Profit:        decimal.New(10),
				ProfitPercent: decimal.New(0.1),
				Duration:      5,
			},
			{
				EntryTime:     6,
				EntryPrice:    decimal.New(110),
				ExitTime:      10,
				ExitPrice:     decimal.New(105),
				Direction:     "short",
				Quantity:      decimal.New(1),
				Profit:        decimal.New(5),
				ProfitPercent: decimal.New(0.045),
				Duration:      4,
			},
		},
		Analysis: AnalysisResult{"key": "value"},
	}
}

func sampleEquityCurve() []metrics.EquityPoint {
	return []metrics.EquityPoint{
		{Equity: decimal.New(1000), Drawdown: decimal.New(0), DrawdownPct: decimal.New(0)},
		{Equity: decimal.New(1050), Drawdown: decimal.New(0), DrawdownPct: decimal.New(0)},
		{Equity: decimal.New(1020), Drawdown: decimal.New(30), DrawdownPct: decimal.New(0.0285)},
	}
}

func TestDefaultExportOptions(t *testing.T) {
	opts := DefaultExportOptions()
	assert.Equal(t, ExportFormatCSV, opts.Format)
	assert.Equal(t, "2006-01-02T15:04:05Z07:00", opts.TimeFormat)
	assert.False(t, opts.PrettyPrint)
	assert.True(t, opts.IncludeHeader)
}

func TestExportCSV(t *testing.T) {
	result := sampleResult()
	buf := &bytes.Buffer{}
	exporter := NewBacktestExporter(DefaultExportOptions())

	err := exporter.Export(result, buf)
	require.NoError(t, err)

	output := buf.String()
	// Should contain summary header and trades header
	assert.Contains(t, output, "metric,value")
	assert.Contains(t, output, "entry_time,exit_time")
	assert.Contains(t, output, "total_trades,2")
	assert.Contains(t, output, "long")
	assert.Contains(t, output, "short")
}

func TestExportJSON(t *testing.T) {
	result := sampleResult()
	buf := &bytes.Buffer{}
	opts := DefaultExportOptions()
	opts.Format = ExportFormatJSON
	exporter := NewBacktestExporter(opts)

	err := exporter.Export(result, buf)
	require.NoError(t, err)

	var output map[string]interface{}
	err = json.Unmarshal(buf.Bytes(), &output)
	require.NoError(t, err)

	summary, ok := output["summary"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, float64(2), summary["total_trades"])

	trades, ok := output["trades"].([]interface{})
	require.True(t, ok)
	assert.Len(t, trades, 2)
}

func TestExportUnsupportedFormat(t *testing.T) {
	buf := &bytes.Buffer{}
	opts := DefaultExportOptions()
	opts.Format = "xml"
	exporter := NewBacktestExporter(opts)

	err := exporter.Export(BacktestResult{}, buf)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported export format")
}

func TestExportTradesCSV(t *testing.T) {
	trades := sampleResult().Trades
	buf := &bytes.Buffer{}
	exporter := NewBacktestExporter(DefaultExportOptions())

	err := exporter.ExportTrades(trades, buf)
	require.NoError(t, err)

	reader := csv.NewReader(buf)
	records, err := reader.ReadAll()
	require.NoError(t, err)
	assert.Equal(t, 3, len(records)) // header + 2 trades
	assert.Equal(t, "entry_time", records[0][0])
	assert.Equal(t, "long", records[1][4])
	assert.Equal(t, "short", records[2][4])
}

func TestExportTradesCSVNoHeader(t *testing.T) {
	trades := sampleResult().Trades
	buf := &bytes.Buffer{}
	opts := DefaultExportOptions()
	opts.IncludeHeader = false
	exporter := NewBacktestExporter(opts)

	err := exporter.ExportTrades(trades, buf)
	require.NoError(t, err)

	reader := csv.NewReader(buf)
	records, err := reader.ReadAll()
	require.NoError(t, err)
	assert.Equal(t, 2, len(records)) // no header
}

func TestExportTradesJSON(t *testing.T) {
	trades := sampleResult().Trades
	buf := &bytes.Buffer{}
	opts := DefaultExportOptions()
	opts.Format = ExportFormatJSON
	exporter := NewBacktestExporter(opts)

	err := exporter.ExportTrades(trades, buf)
	require.NoError(t, err)

	var output []map[string]interface{}
	err = json.Unmarshal(buf.Bytes(), &output)
	require.NoError(t, err)
	assert.Len(t, output, 2)
	assert.Equal(t, float64(0), output[0]["EntryTime"])
}

func TestExportEquityCurveCSV(t *testing.T) {
	curve := sampleEquityCurve()
	buf := &bytes.Buffer{}
	exporter := NewBacktestExporter(DefaultExportOptions())

	err := exporter.ExportEquityCurve(curve, buf)
	require.NoError(t, err)

	reader := csv.NewReader(buf)
	records, err := reader.ReadAll()
	require.NoError(t, err)
	assert.Equal(t, 4, len(records)) // header + 3 points
	assert.Equal(t, "equity", records[0][0])
	assert.Equal(t, "1000", records[1][0])
}

func TestExportEquityCurveJSON(t *testing.T) {
	curve := sampleEquityCurve()
	buf := &bytes.Buffer{}
	opts := DefaultExportOptions()
	opts.Format = ExportFormatJSON
	exporter := NewBacktestExporter(opts)

	err := exporter.ExportEquityCurve(curve, buf)
	require.NoError(t, err)

	var output []map[string]interface{}
	err = json.Unmarshal(buf.Bytes(), &output)
	require.NoError(t, err)
	assert.Len(t, output, 3)
}

func TestExportSummaryCSV(t *testing.T) {
	result := sampleResult()
	buf := &bytes.Buffer{}
	exporter := NewBacktestExporter(DefaultExportOptions())

	err := exporter.ExportSummary(result, buf)
	require.NoError(t, err)

	reader := csv.NewReader(buf)
	records, err := reader.ReadAll()
	require.NoError(t, err)
	assert.Equal(t, 26, len(records)) // header + 25 metrics
	assert.Equal(t, "metric", records[0][0])
	assert.Equal(t, "total_trades", records[1][0])
	assert.Equal(t, "2", records[1][1])
}

func TestExportSummaryJSON(t *testing.T) {
	result := sampleResult()
	buf := &bytes.Buffer{}
	opts := DefaultExportOptions()
	opts.Format = ExportFormatJSON
	exporter := NewBacktestExporter(opts)

	err := exporter.ExportSummary(result, buf)
	require.NoError(t, err)

	var output map[string]interface{}
	err = json.Unmarshal(buf.Bytes(), &output)
	require.NoError(t, err)
	assert.Equal(t, float64(2), output["total_trades"])
	assert.Equal(t, "0.5", output["win_rate"])
}

func TestExportSummaryJSONPrettyPrint(t *testing.T) {
	result := sampleResult()
	buf := &bytes.Buffer{}
	opts := DefaultExportOptions()
	opts.Format = ExportFormatJSON
	opts.PrettyPrint = true
	exporter := NewBacktestExporter(opts)

	err := exporter.ExportSummary(result, buf)
	require.NoError(t, err)

	// Pretty-printed JSON contains indentation
	assert.True(t, strings.Contains(buf.String(), "\n"))
	assert.True(t, strings.Contains(buf.String(), "  "))
}

func TestExportToFile(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "result.csv")
	result := sampleResult()
	exporter := NewBacktestExporter(DefaultExportOptions())

	err := exporter.ExportToFile(result, path)
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "total_trades,2")
}

func TestExportToFileUnsupportedFormat(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "result.xml")
	opts := DefaultExportOptions()
	opts.Format = "xml"
	exporter := NewBacktestExporter(opts)

	err := exporter.ExportToFile(BacktestResult{}, path)
	assert.Error(t, err)
}

func TestExportTradesEmpty(t *testing.T) {
	buf := &bytes.Buffer{}
	exporter := NewBacktestExporter(DefaultExportOptions())

	err := exporter.ExportTrades([]Trade{}, buf)
	require.NoError(t, err)

	reader := csv.NewReader(buf)
	records, err := reader.ReadAll()
	require.NoError(t, err)
	assert.Equal(t, 1, len(records)) // header only
}

func TestExportEquityCurveEmpty(t *testing.T) {
	buf := &bytes.Buffer{}
	exporter := NewBacktestExporter(DefaultExportOptions())

	err := exporter.ExportEquityCurve([]metrics.EquityPoint{}, buf)
	require.NoError(t, err)

	reader := csv.NewReader(buf)
	records, err := reader.ReadAll()
	require.NoError(t, err)
	assert.Equal(t, 1, len(records)) // header only
}

// canonicalTrades builds the 1,000-trade fixture for byte-count tests.
func canonicalTrades(n int) []Trade {
	trades := make([]Trade, n)
	for i := range trades {
		trades[i] = Trade{
			EntryTime:     i * 10,
			EntryPrice:    decimal.New(100 + float64(i)*0.01),
			ExitTime:      i*10 + 5,
			ExitPrice:     decimal.New(101 + float64(i)*0.01),
			Direction:     "long",
			Quantity:      decimal.New(1.5),
			Profit:        decimal.New(10.25),
			ProfitPercent: decimal.New(0.0125),
			Duration:      5,
		}
	}
	return trades
}

func exportWithFormat(format ExportFormat, export func(*BacktestExporter, *bytes.Buffer) error) []byte {
	opts := DefaultExportOptions()
	opts.Format = format
	buf := &bytes.Buffer{}
	if err := export(NewBacktestExporter(opts), buf); err != nil {
		return nil
	}
	return buf.Bytes()
}

func TestExportTradesJSONCompactByteCount(t *testing.T) {
	const n = 1000
	trades := canonicalTrades(n)

	legacy := exportWithFormat(ExportFormatJSON, func(e *BacktestExporter, buf *bytes.Buffer) error {
		return e.ExportTrades(trades, buf)
	})
	compact := exportWithFormat(ExportFormatJSONCompact, func(e *BacktestExporter, buf *bytes.Buffer) error {
		return e.ExportTrades(trades, buf)
	})
	require.NotEmpty(t, legacy)
	require.NotEmpty(t, compact)
	t.Logf("trades(%d): legacy JSON %d bytes (%.1f/trade), compact %d bytes (%.1f/trade, %.1f%% of legacy)",
		n, len(legacy), float64(len(legacy))/n, len(compact), float64(len(compact))/n,
		100*float64(len(compact))/float64(len(legacy)))
	assert.Less(t, 2*len(compact), len(legacy), "compact must be under 50% of legacy")

	var output struct {
		V      int                 `json:"v"`
		Trades [][]json.RawMessage `json:"trades"`
	}
	require.NoError(t, json.Unmarshal(compact, &output))
	assert.Equal(t, 1, output.V)
	require.Len(t, output.Trades, n)
	require.Len(t, output.Trades[0], 9)
	assert.Equal(t, "0", string(output.Trades[0][0]))      // entry time
	assert.Equal(t, "100", string(output.Trades[0][1]))    // entry price, raw number
	assert.Equal(t, `"long"`, string(output.Trades[0][4])) // direction verbatim
}

func TestExportEquityCurveJSONCompactByteCount(t *testing.T) {
	const n = 1000
	curve := make([]metrics.EquityPoint, n)
	for i := range curve {
		curve[i] = metrics.EquityPoint{Equity: decimal.New(10000 + float64(i)), Drawdown: decimal.New(0), DrawdownPct: decimal.New(0)}
	}
	// One point with a real drawdown keeps all three columns.
	curve[n-1].Drawdown = decimal.New(30)
	curve[n-1].DrawdownPct = decimal.New(0.0285)

	legacy := exportWithFormat(ExportFormatJSON, func(e *BacktestExporter, buf *bytes.Buffer) error {
		return e.ExportEquityCurve(curve, buf)
	})
	compact := exportWithFormat(ExportFormatJSONCompact, func(e *BacktestExporter, buf *bytes.Buffer) error {
		return e.ExportEquityCurve(curve, buf)
	})
	require.NotEmpty(t, legacy)
	require.NotEmpty(t, compact)
	t.Logf("equity(%d points): legacy JSON %d bytes, compact %d bytes (%.1f%% of legacy)",
		n, len(legacy), len(compact), 100*float64(len(compact))/float64(len(legacy)))
	assert.Less(t, 2*len(compact), len(legacy), "compact must be under 50% of legacy")

	var output struct {
		V      int                 `json:"v"`
		Points [][]json.RawMessage `json:"points"`
	}
	require.NoError(t, json.Unmarshal(compact, &output))
	require.Len(t, output.Points, n)
	assert.Len(t, output.Points[0], 1, "trailing zero drawdown columns trimmed")
	assert.Len(t, output.Points[n-1], 3)
}

func TestExportJSONCompactFullAndSummary(t *testing.T) {
	result := sampleResult()
	opts := DefaultExportOptions()
	opts.Format = ExportFormatJSONCompact
	buf := &bytes.Buffer{}
	require.NoError(t, NewBacktestExporter(opts).Export(result, buf))

	var output map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(buf.Bytes(), &output))
	assert.Contains(t, output, "summary")
	assert.Contains(t, output, "trades")
	assert.Contains(t, output, "analysis")

	var summary map[string]interface{}
	require.NoError(t, json.Unmarshal(output["summary"], &summary))
	assert.Equal(t, float64(2), summary["tt"])
	// Compact summary decimals are raw JSON numbers, not quoted strings.
	assert.Equal(t, 0.5, summary["wr"])

	// Summary-only export uses the same short keys.
	buf.Reset()
	require.NoError(t, NewBacktestExporter(opts).ExportSummary(result, buf))
	var summaryOnly map[string]interface{}
	require.NoError(t, json.Unmarshal(buf.Bytes(), &summaryOnly))
	assert.Equal(t, float64(1050), summaryOnly["fe"])

	// Nil analysis is omitted instead of encoded as null.
	result.Analysis = nil
	buf.Reset()
	require.NoError(t, NewBacktestExporter(opts).Export(result, buf))
	assert.NotContains(t, buf.String(), `"analysis"`)
}

func TestExportJSONCompactPreservesValues(t *testing.T) {
	trades := []Trade{{
		EntryTime:     3,
		EntryPrice:    decimal.NewFromString("123456789.123456789"),
		ExitTime:      9,
		ExitPrice:     decimal.New(0.045),
		Direction:     `weird "direction"`,
		Quantity:      decimal.New(2),
		Profit:        decimal.New(-10.25),
		ProfitPercent: decimal.New(0),
		Duration:      6,
	}}
	compact := exportWithFormat(ExportFormatJSONCompact, func(e *BacktestExporter, buf *bytes.Buffer) error {
		return e.ExportTrades(trades, buf)
	})
	require.NotEmpty(t, compact)
	assert.Contains(t, string(compact), "123456789.123456789")
	assert.Contains(t, string(compact), `\"direction\"`)

	var output struct {
		Trades [][]interface{} `json:"trades"`
	}
	require.NoError(t, json.Unmarshal(compact, &output))
	require.Len(t, output.Trades, 1)
	assert.Equal(t, `weird "direction"`, output.Trades[0][4])
	assert.Equal(t, float64(3), output.Trades[0][0])
}

func TestExportJSONCompactPrettyAndEmptyAndNonFinite(t *testing.T) {
	opts := DefaultExportOptions()
	opts.Format = ExportFormatJSONCompact
	opts.PrettyPrint = true
	buf := &bytes.Buffer{}
	require.NoError(t, NewBacktestExporter(opts).ExportTrades(sampleResult().Trades, buf))
	assert.Contains(t, buf.String(), "\n")
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(buf.Bytes(), &parsed))

	empty := exportWithFormat(ExportFormatJSONCompact, func(e *BacktestExporter, b *bytes.Buffer) error {
		return e.ExportTrades([]Trade{}, b)
	})
	assert.Equal(t, `{"v":1,"trades":[]}`+"\n", string(empty))

	bad := []Trade{{EntryPrice: decimal.New(math.Inf(1))}}
	err := NewBacktestExporter(DefaultExportOptions()).ExportTrades(bad, &bytes.Buffer{})
	require.NoError(t, err, "legacy CSV path unaffected by compact validation")
	opts.PrettyPrint = false
	err = NewBacktestExporter(opts).ExportTrades(bad, &bytes.Buffer{})
	assert.Error(t, err)
}

func BenchmarkExportTradesJSONCompactBytes(b *testing.B) {
	trades := canonicalTrades(1000)
	opts := DefaultExportOptions()
	opts.Format = ExportFormatJSONCompact
	exporter := NewBacktestExporter(opts)
	probe := &bytes.Buffer{}
	require.NoError(b, exporter.ExportTrades(trades, probe))
	b.ReportMetric(float64(probe.Len()), "payload-B/op")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf := &bytes.Buffer{}
		if err := exporter.ExportTrades(trades, buf); err != nil {
			b.Fatal(err)
		}
	}
}

func TestExportSummaryEmptyResult(t *testing.T) {
	buf := &bytes.Buffer{}
	exporter := NewBacktestExporter(DefaultExportOptions())

	err := exporter.ExportSummary(BacktestResult{}, buf)
	require.NoError(t, err)

	reader := csv.NewReader(buf)
	records, err := reader.ReadAll()
	require.NoError(t, err)
	assert.Equal(t, 26, len(records))   // header + 25 metrics with zero values
	assert.Equal(t, "0", records[1][1]) // total_trades = 0
}
