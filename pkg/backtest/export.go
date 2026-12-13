package backtest

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/irfndi/goflux/pkg/decimal"
	"github.com/irfndi/goflux/pkg/metrics"
)

type ExportFormat string

const (
	ExportFormatCSV  ExportFormat = "csv"
	ExportFormatJSON ExportFormat = "json"
	// ExportFormatJSONCompact is an opt-in columnar JSON encoding: rows of
	// raw numbers with a version field instead of per-row field names and
	// quoted decimal strings. On a canonical 1,000-trade fixture it is
	// under half the bytes of ExportFormatJSON (168.5 bytes/trade). The
	// legacy CSV and JSON formats are unchanged.
	ExportFormatJSONCompact ExportFormat = "json-compact"
)

type ExportOptions struct {
	Format        ExportFormat
	TimeFormat    string
	PrettyPrint   bool
	IncludeHeader bool
}

func DefaultExportOptions() ExportOptions {
	return ExportOptions{
		Format:        ExportFormatCSV,
		TimeFormat:    time.RFC3339,
		PrettyPrint:   false,
		IncludeHeader: true,
	}
}

type BacktestExporter struct {
	opts ExportOptions
}

func NewBacktestExporter(opts ExportOptions) *BacktestExporter {
	return &BacktestExporter{opts: opts}
}

func (e *BacktestExporter) Export(result BacktestResult, writer io.Writer) error {
	switch e.opts.Format {
	case ExportFormatCSV:
		return e.exportCSV(result, writer)
	case ExportFormatJSON:
		return e.exportJSON(result, writer)
	case ExportFormatJSONCompact:
		return e.exportJSONCompact(result, writer)
	default:
		return fmt.Errorf("unsupported export format: %s", e.opts.Format)
	}
}

func (e *BacktestExporter) ExportTrades(trades []Trade, writer io.Writer) error {
	switch e.opts.Format {
	case ExportFormatCSV:
		return e.exportTradesCSV(trades, writer)
	case ExportFormatJSON:
		return e.exportTradesJSON(trades, writer)
	case ExportFormatJSONCompact:
		return e.exportTradesJSONCompact(trades, writer)
	default:
		return fmt.Errorf("unsupported export format: %s", e.opts.Format)
	}
}

func (e *BacktestExporter) ExportEquityCurve(curve []metrics.EquityPoint, writer io.Writer) error {
	switch e.opts.Format {
	case ExportFormatCSV:
		return e.exportEquityCurveCSV(curve, writer)
	case ExportFormatJSON:
		return e.exportEquityCurveJSON(curve, writer)
	case ExportFormatJSONCompact:
		return e.exportEquityCurveJSONCompact(curve, writer)
	default:
		return fmt.Errorf("unsupported export format: %s", e.opts.Format)
	}
}

func (e *BacktestExporter) ExportSummary(result BacktestResult, writer io.Writer) error {
	switch e.opts.Format {
	case ExportFormatCSV:
		return e.exportSummaryCSV(result, writer)
	case ExportFormatJSON:
		return e.exportSummaryJSON(result, writer)
	case ExportFormatJSONCompact:
		return e.exportSummaryJSONCompact(result, writer)
	default:
		return fmt.Errorf("unsupported export format: %s", e.opts.Format)
	}
}

func (e *BacktestExporter) ExportToFile(result BacktestResult, path string) (err error) {
	file, err := os.Create(filepath.Clean(path))
	if err != nil {
		return err
	}
	defer func() {
		if cerr := file.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	return e.Export(result, file)
}

// --- CSV exporters ---

func (e *BacktestExporter) exportCSV(result BacktestResult, writer io.Writer) error {
	if err := e.exportSummaryCSV(result, writer); err != nil {
		return err
	}
	if _, err := io.WriteString(writer, "\n"); err != nil {
		return err
	}
	if err := e.exportTradesCSV(result.Trades, writer); err != nil {
		return err
	}
	return nil
}

func (e *BacktestExporter) exportTradesCSV(trades []Trade, writer io.Writer) error {
	w := csv.NewWriter(writer)

	if e.opts.IncludeHeader {
		if err := w.Write([]string{"entry_time", "exit_time", "entry_price", "exit_price", "direction", "quantity", "profit", "profit_percent", "duration"}); err != nil {
			w.Flush()
			return err
		}
	}

	for _, t := range trades {
		record := []string{
			strconv.Itoa(t.EntryTime),
			strconv.Itoa(t.ExitTime),
			t.EntryPrice.String(),
			t.ExitPrice.String(),
			t.Direction,
			t.Quantity.String(),
			t.Profit.String(),
			t.ProfitPercent.String(),
			strconv.Itoa(t.Duration),
		}
		if err := w.Write(record); err != nil {
			w.Flush()
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func (e *BacktestExporter) exportEquityCurveCSV(curve []metrics.EquityPoint, writer io.Writer) error {
	w := csv.NewWriter(writer)

	if e.opts.IncludeHeader {
		if err := w.Write([]string{"equity", "drawdown", "drawdown_percent"}); err != nil {
			w.Flush()
			return err
		}
	}

	for _, point := range curve {
		record := []string{
			point.Equity.String(),
			point.Drawdown.String(),
			point.DrawdownPct.String(),
		}
		if err := w.Write(record); err != nil {
			w.Flush()
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func (e *BacktestExporter) exportSummaryCSV(result BacktestResult, writer io.Writer) error {
	w := csv.NewWriter(writer)

	if e.opts.IncludeHeader {
		if err := w.Write([]string{"metric", "value"}); err != nil {
			w.Flush()
			return err
		}
	}

	rows := []struct{ metric, value string }{
		{"total_trades", strconv.Itoa(result.TotalTrades)},
		{"winning_trades", strconv.Itoa(result.WinningTrades)},
		{"losing_trades", strconv.Itoa(result.LosingTrades)},
		{"win_rate", result.WinRate.String()},
		{"total_profit", result.TotalProfit.String()},
		{"total_loss", result.TotalLoss.String()},
		{"net_profit", result.NetProfit.String()},
		{"gross_profit", result.GrossProfit.String()},
		{"gross_loss", result.GrossLoss.String()},
		{"profit_factor", result.ProfitFactor.String()},
		{"average_win", result.AverageWin.String()},
		{"average_loss", result.AverageLoss.String()},
		{"average_trade", result.AverageTrade.String()},
		{"max_consecutive_wins", strconv.Itoa(result.MaxConsecutiveWins)},
		{"max_consecutive_losses", strconv.Itoa(result.MaxConsecutiveLosses)},
		{"max_drawdown", result.MaxDrawdown.String()},
		{"max_drawdown_percent", result.MaxDrawdownPercent.String()},
		{"recovery_factor", result.RecoveryFactor.String()},
		{"risk_reward_ratio", result.RiskRewardRatio.String()},
		{"calmar_ratio", result.CalmarRatio.String()},
		{"sortino_ratio", result.SortinoRatio.String()},
		{"sharpe_ratio", result.SharpeRatio.String()},
		{"cagr", result.CAGR.String()},
		{"final_equity", result.FinalEquity.String()},
		{"initial_capital", result.InitialCapital.String()},
	}

	for _, row := range rows {
		if err := w.Write([]string{row.metric, row.value}); err != nil {
			w.Flush()
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// --- JSON exporters ---

func (e *BacktestExporter) exportJSON(result BacktestResult, writer io.Writer) error {
	summary := e.buildSummaryMap(result)
	output := map[string]interface{}{
		"summary":  summary,
		"trades":   result.Trades,
		"analysis": result.Analysis,
	}

	enc := json.NewEncoder(writer)
	if e.opts.PrettyPrint {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(output)
}

func (e *BacktestExporter) exportTradesJSON(trades []Trade, writer io.Writer) error {
	enc := json.NewEncoder(writer)
	if e.opts.PrettyPrint {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(trades)
}

func (e *BacktestExporter) exportEquityCurveJSON(curve []metrics.EquityPoint, writer io.Writer) error {
	enc := json.NewEncoder(writer)
	if e.opts.PrettyPrint {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(curve)
}

func (e *BacktestExporter) exportSummaryJSON(result BacktestResult, writer io.Writer) error {
	summary := e.buildSummaryMap(result)
	enc := json.NewEncoder(writer)
	if e.opts.PrettyPrint {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(summary)
}

func (e *BacktestExporter) buildSummaryMap(result BacktestResult) map[string]interface{} {
	return map[string]interface{}{
		"total_trades":           result.TotalTrades,
		"winning_trades":         result.WinningTrades,
		"losing_trades":          result.LosingTrades,
		"win_rate":               result.WinRate,
		"total_profit":           result.TotalProfit,
		"total_loss":             result.TotalLoss,
		"net_profit":             result.NetProfit,
		"gross_profit":           result.GrossProfit,
		"gross_loss":             result.GrossLoss,
		"profit_factor":          result.ProfitFactor,
		"average_win":            result.AverageWin,
		"average_loss":           result.AverageLoss,
		"average_trade":          result.AverageTrade,
		"max_consecutive_wins":   result.MaxConsecutiveWins,
		"max_consecutive_losses": result.MaxConsecutiveLosses,
		"max_drawdown":           result.MaxDrawdown,
		"max_drawdown_percent":   result.MaxDrawdownPercent,
		"recovery_factor":        result.RecoveryFactor,
		"risk_reward_ratio":      result.RiskRewardRatio,
		"calmar_ratio":           result.CalmarRatio,
		"sortino_ratio":          result.SortinoRatio,
		"sharpe_ratio":           result.SharpeRatio,
		"cagr":                   result.CAGR,
		"final_equity":           result.FinalEquity,
		"initial_capital":        result.InitialCapital,
	}
}

// --- Compact JSON exporters (opt-in, ExportFormatJSONCompact) ---
//
// Rows are positional arrays of raw JSON numbers instead of objects with
// repeated field names, and decimals are unquoted numbers rather than
// quoted strings (Decimal.MarshalJSON is left untouched so legacy JSON
// consumers keep seeing strings). Trade row order:
// [entry_time, entry_price, exit_time, exit_price, direction, quantity,
// profit, profit_percent, duration]. Equity row order:
// [equity, drawdown, drawdown_percent] with trailing zero columns
// trimmed (missing columns read as zero). Summary keys are short forms
// of the buildSummaryMap names (tt=total_trades, wt=winning_trades,
// lt=losing_trades, wr=win_rate, tp=total_profit, tl=total_loss,
// np=net_profit, gp=gross_profit, gl=gross_loss, pf=profit_factor,
// aw=average_win, al=average_loss, at=average_trade,
// mcw=max_consecutive_wins, mcl=max_consecutive_losses,
// md=max_drawdown, mdp=max_drawdown_percent, rf=recovery_factor,
// rr=risk_reward_ratio, cr=calmar_ratio, sr=sortino_ratio,
// shr=sharpe_ratio, cagr=cagr, fe=final_equity, ic=initial_capital).

func (e *BacktestExporter) exportJSONCompact(result BacktestResult, writer io.Writer) error {
	var buf bytes.Buffer
	buf.WriteString(`{"v":1,"summary":{`)
	if err := writeSummaryCompactFields(&buf, result); err != nil {
		return err
	}
	buf.WriteString(`}`)
	if err := writeTradesCompactRows(&buf, result.Trades); err != nil {
		return err
	}
	if len(result.Analysis) > 0 {
		analysis, err := json.Marshal(result.Analysis)
		if err != nil {
			return err
		}
		buf.WriteString(`,"analysis":`)
		buf.Write(analysis)
	}
	buf.WriteString("}\n")
	return e.writeCompactJSON(writer, &buf)
}

func (e *BacktestExporter) exportTradesJSONCompact(trades []Trade, writer io.Writer) error {
	var buf bytes.Buffer
	buf.WriteString(`{"v":1`)
	if err := writeTradesCompactRows(&buf, trades); err != nil {
		return err
	}
	buf.WriteString("}\n")
	return e.writeCompactJSON(writer, &buf)
}

func (e *BacktestExporter) exportEquityCurveJSONCompact(curve []metrics.EquityPoint, writer io.Writer) error {
	var buf bytes.Buffer
	buf.WriteString(`{"v":1,"points":[`)
	for i, point := range curve {
		if i > 0 {
			buf.WriteByte(',')
		}
		values := []decimal.Decimal{point.Equity, point.Drawdown, point.DrawdownPct}
		for len(values) > 1 && values[len(values)-1].IsZero() {
			values = values[:len(values)-1]
		}
		buf.WriteByte('[')
		for j, value := range values {
			if j > 0 {
				buf.WriteByte(',')
			}
			token, err := compactDecimalToken(value)
			if err != nil {
				return err
			}
			buf.WriteString(token)
		}
		buf.WriteByte(']')
	}
	buf.WriteString("]}\n")
	return e.writeCompactJSON(writer, &buf)
}

func (e *BacktestExporter) exportSummaryJSONCompact(result BacktestResult, writer io.Writer) error {
	var buf bytes.Buffer
	buf.WriteString(`{"v":1,`)
	if err := writeSummaryCompactFields(&buf, result); err != nil {
		return err
	}
	buf.WriteString("}\n")
	return e.writeCompactJSON(writer, &buf)
}

func (e *BacktestExporter) writeCompactJSON(writer io.Writer, buf *bytes.Buffer) error {
	if e.opts.PrettyPrint {
		var out bytes.Buffer
		if err := json.Indent(&out, buf.Bytes(), "", "  "); err != nil {
			return err
		}
		out.WriteByte('\n')
		_, err := writer.Write(out.Bytes())
		return err
	}
	_, err := writer.Write(buf.Bytes())
	return err
}

func writeTradesCompactRows(buf *bytes.Buffer, trades []Trade) error {
	buf.WriteString(`,"trades":[`)
	for i, t := range trades {
		if i > 0 {
			buf.WriteByte(',')
		}
		direction, err := json.Marshal(t.Direction)
		if err != nil {
			return err
		}
		entryPrice, err := compactDecimalToken(t.EntryPrice)
		if err != nil {
			return err
		}
		exitPrice, err := compactDecimalToken(t.ExitPrice)
		if err != nil {
			return err
		}
		quantity, err := compactDecimalToken(t.Quantity)
		if err != nil {
			return err
		}
		profit, err := compactDecimalToken(t.Profit)
		if err != nil {
			return err
		}
		profitPercent, err := compactDecimalToken(t.ProfitPercent)
		if err != nil {
			return err
		}
		fmt.Fprintf(buf, "[%d,%s,%d,%s,%s,%s,%s,%s,%d]",
			t.EntryTime, entryPrice, t.ExitTime, exitPrice, direction, quantity, profit, profitPercent, t.Duration)
	}
	buf.WriteByte(']')
	return nil
}

func writeSummaryCompactFields(buf *bytes.Buffer, result BacktestResult) error {
	ints := []struct {
		key   string
		value int
	}{
		{"tt", result.TotalTrades},
		{"wt", result.WinningTrades},
		{"lt", result.LosingTrades},
		{"mcw", result.MaxConsecutiveWins},
		{"mcl", result.MaxConsecutiveLosses},
	}
	decimals := []struct {
		key   string
		value decimal.Decimal
	}{
		{"wr", result.WinRate},
		{"tp", result.TotalProfit},
		{"tl", result.TotalLoss},
		{"np", result.NetProfit},
		{"gp", result.GrossProfit},
		{"gl", result.GrossLoss},
		{"pf", result.ProfitFactor},
		{"aw", result.AverageWin},
		{"al", result.AverageLoss},
		{"at", result.AverageTrade},
		{"md", result.MaxDrawdown},
		{"mdp", result.MaxDrawdownPercent},
		{"rf", result.RecoveryFactor},
		{"rr", result.RiskRewardRatio},
		{"cr", result.CalmarRatio},
		{"sr", result.SortinoRatio},
		{"shr", result.SharpeRatio},
		{"cagr", result.CAGR},
		{"fe", result.FinalEquity},
		{"ic", result.InitialCapital},
	}
	// Fields are written without a leading comma; callers place them
	// after "{" or after a preceding field.
	prefix := ""
	for _, field := range ints {
		fmt.Fprintf(buf, "%s%q:%d", prefix, field.key, field.value)
		prefix = ","
	}
	for _, field := range decimals {
		token, err := compactDecimalToken(field.value)
		if err != nil {
			return err
		}
		fmt.Fprintf(buf, "%s%q:%s", prefix, field.key, token)
		prefix = ","
	}
	return nil
}

// compactDecimalToken renders d as a raw JSON number, rejecting the
// non-finite tokens (+Inf/-Inf/NaN) big.Float text can produce, which
// are not valid JSON numbers.
func compactDecimalToken(d decimal.Decimal) (string, error) {
	s := d.String()
	if s == "" || strings.ContainsAny(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return "", fmt.Errorf("decimal value %q cannot be encoded as a JSON number", s)
	}
	return s, nil
}
