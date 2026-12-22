package fairs

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
)

// WriteCSV exports every fair, one line each. The layout is this tool's own.
func (b *Book) WriteCSV(w io.Writer, today Date) error {
	// The byte-order mark makes Excel read Hindi, Tamil or Filipino names correctly.
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	out := csv.NewWriter(w)
	cur := b.Currency
	_ = out.Write([]string{"Fair", "City", "First day", "Last day", "Dates confirmed", "Applications open", "Applications close",
		"Selection", "Jury needs", "Samples due", "Samples sent", "Documents not ready", "Stall fee quoted " + cur, "Pay by", "Status",
		"Sales at fair " + cur, "Later orders " + cur, "Cost of goods " + cur, "Stall cost " + cur, "Travel and stay " + cur,
		"Helpers and other " + cur, "Leads", "Kept " + cur, "Why no result", "Not returned " + cur, "Apply at", "Notes", "After-fair note"})
	for _, f := range b.Fairs {
		l := f.Log
		if l == nil {
			l = &Log{}
		}
		leads, kept := "", ""
		if l.Leads != nil {
			leads = strconv.Itoa(*l.Leads)
		}
		why := ""
		if f.Status == Paid && f.Starts != "" {
			r, reason, ok := f.Result(today)
			why = reason
			if ok {
				kept = r.Kept.String()
			}
		}
		var left []string
		for _, d := range f.Documents {
			if !d.Ready {
				left = append(left, d.Name)
			}
		}
		_ = out.Write([]string{text(f.Name), text(f.City), string(f.Starts), string(f.Ends), yesNo(f.Confirmed), string(f.Opens), string(f.Closes),
			string(f.Jury), text(f.JuryNeeds), string(f.SamplesDue), yesNo(f.SamplesSent), text(strings.Join(left, "; ")), amount(f.StallFee), string(f.PayBy), f.Status.Label(),
			amount(l.Sales), amount(l.Later), amount(l.Goods), amount(l.Stall), amount(l.Travel),
			amount(l.Other), leads, kept, why, amount(f.NotReturned), text(f.ApplyAt), text(f.Notes), text(l.Note)})
	}
	out.Flush()
	return out.Error()
}

// text stops a spreadsheet from running typed text as a formula.
func text(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func amount(m *Money) string {
	if m == nil {
		return ""
	}
	return m.String()
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
