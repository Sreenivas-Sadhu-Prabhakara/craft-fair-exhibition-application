// Package fairs holds the rules of the craft-fair tracker: what is due, which
// fairs clash, and which ones paid off. It does no input or output.
package fairs

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Date is a calendar day as YYYY-MM-DD, or "" when it is not known. Valid dates
// sort correctly as plain strings.
type Date string

const dateLayout = "2006-01-02"

// Today is the current day on this computer's clock.
func Today() Date { return Date(time.Now().Format(dateLayout)) }

func (d Date) time() time.Time {
	t, _ := time.Parse(dateLayout, string(d))
	return t
}

func (d Date) valid() bool {
	t, err := time.Parse(dateLayout, string(d))
	return err == nil && t.Year() >= 2000 && t.Year() <= 2100
}

// Add moves a date by whole days.
func (d Date) Add(days int) Date { return Date(d.time().AddDate(0, 0, days).Format(dateLayout)) }

// Until counts the days from d to other; negative when other is earlier.
func (d Date) Until(other Date) int { return int(other.time().Sub(d.time()).Hours() / 24) }

func later(a, b Date) Date { return max(a, b) }

func earlier(a, b Date) Date { return min(a, b) }

// Money is an amount in paise or centavos. In JSON it is an exact decimal
// string ("1250.50"), so no amount ever passes through a binary float.
type Money int64

// maxMoney is 100 crore (1 billion) rupees or pesos: far above any stall, and
// small enough that no sum in this package can overflow.
const maxMoney = 1_000_000_000_00

var (
	plainAmount   = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)
	groupedAmount = regexp.MustCompile(`^\d{1,3}(,\d{2,3})*,\d{3}(\.\d{1,2})?$`)
)

// ParseMoney reads "1250", "1250.5", "1,250.50" or "1,50,000". It refuses
// anything it would have to guess at, such as "1,5" or "1250.505".
func ParseMoney(raw string) (Money, error) {
	s := strings.TrimSpace(raw)
	if !plainAmount.MatchString(s) && !groupedAmount.MatchString(s) {
		return 0, fmt.Errorf("%q is not an amount: type it like 1250 or 1250.50, without a sign or a currency symbol", raw)
	}
	whole, cents, _ := strings.Cut(strings.ReplaceAll(s, ",", ""), ".")
	n, err := strconv.ParseInt(whole+(cents + "00")[:2], 10, 64)
	if err != nil || n > maxMoney {
		return 0, fmt.Errorf("%q is too large for this tool: the limit is 1,000,000,000", raw)
	}
	return Money(n), nil
}

func (m Money) String() string {
	sign := ""
	if m < 0 {
		sign, m = "-", -m
	}
	return fmt.Sprintf("%s%d.%02d", sign, m/100, m%100)
}

func (m Money) MarshalJSON() ([]byte, error) { return json.Marshal(m.String()) }

func (m *Money) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("an amount must be text such as \"1250.50\", not %s", raw)
	}
	parsed, err := ParseMoney(s)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// divide rounds a/b to the nearest whole paisa or centavo, halves away from
// zero. b must be positive.
func divide(a, b int64) Money {
	if a < 0 {
		return -divide(-a, b)
	}
	return Money((a + b/2) / b)
}
