package answer

import (
	"fmt"
	"strconv"
	"strings"

	"unpack/internal/metrics"
)

// Kind says what a piece of a sentence is. Only a figure may carry a calculated number.
type Kind string

const (
	Text   Kind = "text"
	Name   Kind = "name" // a seller or district, which may have a digit in it
	Date   Kind = "date"
	Figure Kind = "figure"
)

// Piece is part of a sentence or one cell of a table. A figure names the receipt behind it.
type Piece struct {
	Kind    Kind   `json:"kind"`
	Text    string `json:"text"`
	Receipt string `json:"receipt,omitempty"`

	calc calc
}

// Line is a sentence.
type Line []Piece

func (l Line) String() string {
	var b strings.Builder
	for _, p := range l {
		b.WriteString(p.Text)
	}
	return b.String()
}

func text(s string) Piece { return Piece{Kind: Text, Text: s} }
func name(s string) Piece { return Piece{Kind: Name, Text: s} }
func date(s string) Piece { return Piece{Kind: Date, Text: s} }

// ref points at one row of a receipt's result.
type ref struct{ receipt, period, key string }

type op int

const (
	value    op = iota // a
	negative           // a, written as a deduction
	change             // a - b, with its sign
	size               // a - b, without its sign
	percent            // a - b as a share of b, without its sign
	signed             // the same with its sign
	share              // a - b as a share of c - d
	count              // how many rows a has
)

// calc is how a figure is worked out from query results. Each side is the sum of its rows.
type calc struct {
	op         op
	a, b, c, d []ref
}

// results finds the rows behind receipts.
type results map[string]result

type result struct {
	metrics.Result
	at map[[2]string]metrics.Value // by period and key
}

func newResult(r metrics.Result) result {
	out := result{r, make(map[[2]string]metrics.Value, len(r.Rows))}
	for _, row := range r.Rows {
		out.at[[2]string{row.Period, row.Key}] = row.Value
	}
	return out
}

// sum adds rows up. A count without a row is zero, because the days were checked to be there.
func (r results) sum(refs []ref) (metrics.Value, metrics.Unit, error) {
	var out metrics.Value
	var unit metrics.Unit
	for _, want := range refs {
		res, ok := r[want.receipt]
		if !ok {
			return out, unit, fmt.Errorf("no receipt %q", want.receipt)
		}
		unit = res.Metric.Unit
		v := res.at[[2]string{want.period, want.key}] // without a row: nothing over nothing
		if unit == metrics.Minutes && len(refs) > 1 {
			return out, unit, fmt.Errorf("medians cannot be added")
		}
		out.Num += v.Num
		if unit == metrics.Percent {
			out.Den += v.Den
		} else if v.Den != 0 {
			out.Den = v.Den
		}
	}
	if out.Den == 0 {
		if unit == metrics.Percent || unit == metrics.Minutes {
			return out, unit, errNoData
		}
		out.Den = 1
	}
	return out, unit, nil
}

var errNoData = fmt.Errorf("there is nothing to measure")

// write works the calculation out and puts it in words.
func (r results) write(c calc) (string, error) {
	if c.op == count {
		return grouped(int64(len(c.a))), nil
	}
	a, unit, err := r.sum(c.a)
	if err != nil {
		return "", err
	}
	switch c.op {
	case value:
		return amount(rounded(a, unit), unit), nil
	case negative:
		return "−" + amount(rounded(a, unit), unit), nil
	}
	b, _, err := r.sum(c.b)
	if err != nil {
		return "", err
	}
	switch c.op {
	case change, size:
		// The difference of the two figures as shown, so a reader who subtracts gets the same.
		n := rounded(a, unit) - rounded(b, unit)
		s := amount(max(n, -n), unit)
		if unit == metrics.Percent {
			s = strings.TrimSuffix(s, "%") + " points"
		}
		if c.op == change {
			s = sign(n) + s
		}
		return s, nil
	case percent, signed:
		n := a.Num - b.Num
		if b.Num == 0 {
			return "", fmt.Errorf("no percentage of zero")
		}
		if c.op == signed {
			return ChangeInPercent(b.Num, a.Num), nil
		}
		return tenths(ratio(max(n, -n), b.Num, 1000)) + "%", nil
	case share:
		whole, _, err := r.sum(c.c)
		if err != nil {
			return "", err
		}
		less, _, err := r.sum(c.d)
		if err != nil {
			return "", err
		}
		if whole.Num == less.Num {
			return "", fmt.Errorf("no share of zero")
		}
		part, all := a.Num-b.Num, whole.Num-less.Num
		if all < 0 {
			part, all = -part, -all
		}
		return grouped(ratio(part, all, 100)) + "%", nil
	}
	return "", fmt.Errorf("unknown calculation %d", c.op)
}

// ratio is n × scale ÷ d, rounded to the nearest whole number, halves away from zero.
func ratio(n, d, scale int64) int64 {
	if n < 0 {
		return -ratio(-n, d, scale)
	}
	return (2*n*scale + d) / (2 * d)
}

// rounded is a value as it is shown: whole orders, dollars and hours, tenths of a percent and of a minute.
func rounded(v metrics.Value, unit metrics.Unit) int64 {
	switch unit {
	case metrics.Percent:
		return ratio(v.Num, v.Den, 1000)
	case metrics.Minutes:
		return ratio(v.Num, v.Den, 10)
	default:
		return ratio(v.Num, v.Den, 1)
	}
}

func amount(n int64, unit metrics.Unit) string {
	switch unit {
	case metrics.Dollars:
		if n < 0 {
			return "−S$" + grouped(-n)
		}
		return "S$" + grouped(n)
	case metrics.Percent:
		return tenths(n) + "%"
	case metrics.Minutes:
		return strings.TrimSuffix(tenths(n), ".0") + " min"
	case metrics.Hours:
		return grouped(n) + " hours"
	default:
		return grouped(n)
	}
}

// ChangeInPercent writes the change from before to after as answers do. before is not zero.
func ChangeInPercent(before, after int64) string {
	n := after - before
	return sign(n) + tenths(ratio(max(n, -n), before, 1000)) + "%"
}

func tenths(n int64) string { return grouped(n/10) + "." + strconv.FormatInt(n%10, 10) }

func sign(n int64) string {
	switch {
	case n < 0:
		return "−"
	case n > 0:
		return "+"
	default:
		return ""
	}
}

func grouped(n int64) string {
	if n < 0 {
		return "−" + grouped(-n)
	}
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
