package fairs

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Status is where one application stands.
type Status string

const (
	Considering Status = "considering"
	Applied     Status = "applied"
	Waitlisted  Status = "waitlisted"
	Accepted    Status = "accepted"
	Paid        Status = "paid"
	Rejected    Status = "rejected"
	Withdrawn   Status = "withdrawn"
)

var statusLabels = map[Status]string{
	Considering: "Not applied yet",
	Applied:     "Applied, no answer yet",
	Waitlisted:  "Waitlisted",
	Accepted:    "Accepted, not paid",
	Paid:        "Paid, stall confirmed",
	Rejected:    "Not selected",
	Withdrawn:   "Not going",
}

// Statuses lists every status with its label, in the order an application moves.
func Statuses() [][2]string {
	out := [][2]string{}
	for _, s := range []Status{Considering, Applied, Waitlisted, Accepted, Paid, Rejected, Withdrawn} {
		out = append(out, [2]string{string(s), s.Label()})
	}
	return out
}

// Label is the status in words.
func (s Status) Label() string { return statusLabels[s] }

// live means the fair may still happen for this maker.
func (s Status) live() bool { return s != Rejected && s != Withdrawn }

// committed means the organiser has said yes.
func (s Status) committed() bool { return s == Accepted || s == Paid }

// Jury is how the fair selects its sellers.
type Jury string

const (
	JuryUnknown Jury = "unknown"
	JuryNone    Jury = "none"
	JuryPhotos  Jury = "photos"
	JurySamples Jury = "samples"
)

// Document is one paper the organiser asks for.
type Document struct {
	Name  string `json:"name"`
	Ready bool   `json:"ready"`
}

// Change is one status the application has held and the day it was recorded.
type Change struct {
	Status   Status `json:"status"`
	Recorded Date   `json:"recorded"`
}

// Log is what the fair brought in and cost. A nil amount means "not filled in",
// which is never treated as nought, except Later: see Missing.
type Log struct {
	Sales  *Money `json:"sales"`  // sold at the stall
	Later  *Money `json:"later"`  // orders paid for afterwards because of the fair
	Goods  *Money `json:"goods"`  // what the goods in Sales and Later cost to make
	Stall  *Money `json:"stall"`  // stall and application fees, power, furniture
	Travel *Money `json:"travel"` // travel, freight, stay, food
	Other  *Money `json:"other"`  // helpers, packing, card charges
	Leads  *int   `json:"leads"`  // contacts taken; a count, never money
	Note   string `json:"note"`
}

// Missing names the figures still needed before a result can be worked out.
func (l *Log) Missing() []string {
	var out []string
	for _, f := range []struct {
		value *Money
		name  string
	}{
		{l.Sales, "sales at the fair"}, {l.Goods, "cost of the goods sold"}, {l.Stall, "stall cost"},
		{l.Travel, "travel and stay"}, {l.Other, "helpers and other costs"},
	} {
		if f.value == nil {
			out = append(out, f.name)
		}
	}
	return out
}

// Fair is one edition of one fair, with this maker's application to it.
type Fair struct {
	ID          int        `json:"id"`
	Rev         int        `json:"rev"`
	Name        string     `json:"name"`
	City        string     `json:"city"`
	ApplyAt     string     `json:"applyAt"`
	Starts      Date       `json:"starts"`
	Ends        Date       `json:"ends"`
	Confirmed   bool       `json:"confirmed"` // the organiser has announced every date here
	DaysBefore  int        `json:"daysBefore"`
	DaysAfter   int        `json:"daysAfter"`
	Opens       Date       `json:"opens"`
	Closes      Date       `json:"closes"`
	Jury        Jury       `json:"jury"`
	JuryNeeds   string     `json:"juryNeeds"`
	SamplesDue  Date       `json:"samplesDue"`
	SamplesSent bool       `json:"samplesSent"`
	Documents   []Document `json:"documents"`
	StallFee    *Money     `json:"stallFee"` // as quoted; what was really paid goes in the log
	PayBy       Date       `json:"payBy"`
	NotReturned *Money     `json:"notReturned"` // lost on an edition the maker did not do
	Notes       string     `json:"notes"`
	Status      Status     `json:"status"`
	History     []Change   `json:"history"`
	Log         *Log       `json:"log"`
}

var yearInName = regexp.MustCompile(`\s*[-–(,]?\s*\b20\d\d(\s*[-–/]\s*\d{2,4})?\b\)?`)

// series is the fair's name without its year, so that editions typed as
// "Winter Bazaar 2025" and "winter bazaar 2026" are ranked as one fair.
func (f Fair) series() string {
	if s := strings.TrimSpace(yearInName.ReplaceAllString(f.Name, "")); s != "" {
		return s
	}
	return f.Name
}

func (f Fair) seriesKey() string { return matchKey(f.series()) + "\n" + matchKey(f.City) }

// matchKey keeps only letters, digits and marks, lower-cased, so that
// "Sikat-Pinoy" and "sikat pinoy." are one fair. Marks stay: they are the
// vowel signs of Indic scripts, and dropping them would merge different words.
func matchKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func (f Fair) hasMoney() bool {
	if f.StallFee != nil || f.NotReturned != nil {
		return true
	}
	l := f.Log
	return l != nil && (l.Sales != nil || l.Later != nil || l.Goods != nil || l.Stall != nil || l.Travel != nil || l.Other != nil)
}

// Book is everything the tool stores.
type Book struct {
	Version  int    `json:"version"`
	Currency string `json:"currency"` // "INR", "PHP", or "" until the maker chooses
	NextID   int    `json:"nextId"`
	Fairs    []Fair `json:"fairs"`
}

// New is an empty book.
func New() *Book { return &Book{Version: 1, NextID: 1, Fairs: []Fair{}} }

// ErrChanged reports an edit made from an out-of-date copy.
var ErrChanged = errors.New("nothing was saved, because this fair was changed or deleted after you opened it. The list is now up to date. If a form is open, note what you typed, press Cancel and open the fair again")

// HasMoney reports whether any amount is recorded.
func (b *Book) HasMoney() bool {
	for _, f := range b.Fairs {
		if f.hasMoney() {
			return true
		}
	}
	return false
}

// SetCurrency picks the one currency of the book. It cannot change once an
// amount is recorded, because that would relabel rupees as pesos.
func (b *Book) SetCurrency(code string) error {
	if code != "INR" && code != "PHP" {
		return errors.New("choose Indian rupees or Philippine pesos")
	}
	if code != b.Currency && b.HasMoney() {
		return errors.New("the currency cannot change once an amount is recorded: the figures would keep their numbers and change their meaning")
	}
	b.Currency = code
	return nil
}

// Check refuses a book read from disk that this tool could not have written,
// so a damaged file stops the program instead of showing wrong answers.
func (b *Book) Check() error {
	if b.Fairs == nil {
		return errors.New("it has no list of fairs")
	}
	if b.Currency != "" && b.Currency != "INR" && b.Currency != "PHP" {
		return fmt.Errorf("its currency %q is not one this tool knows", b.Currency)
	}
	if b.Currency == "" && b.HasMoney() {
		return errors.New("it holds amounts but no currency")
	}
	seen := map[int]bool{}
	for i, f := range b.Fairs {
		if f.ID <= 0 || f.ID >= b.NextID || seen[f.ID] || f.Rev <= 0 || len(f.History) == 0 {
			return fmt.Errorf("fair %d in the file has a missing or repeated number, or no history", i+1)
		}
		seen[f.ID] = true
		// A log was checked against the day it was saved; a clock set back since must not lock the maker out.
		if err := f.check("2100-12-31"); err != nil {
			return fmt.Errorf("fair %d in the file (%s): %w", i+1, f.Name, err)
		}
	}
	return nil
}

// Put adds a fair (ID 0) or replaces one, after checking all of it.
func (b *Book) Put(in Fair, today Date) (Fair, error) {
	if err := in.check(today); err != nil {
		return Fair{}, err
	}
	if in.hasMoney() && b.Currency == "" {
		return Fair{}, errors.New("choose your currency at the top of the page before you enter an amount")
	}
	at := -1
	for i, f := range b.Fairs {
		if f.ID == in.ID {
			at = i
		} else if f.Starts != "" && f.Starts == in.Starts && f.seriesKey() == in.seriesKey() {
			return Fair{}, fmt.Errorf("%s starting %s is already recorded: two copies would count its result twice", f.Name, f.Starts)
		}
	}
	in.History = nil
	if in.ID != 0 {
		if at < 0 || b.Fairs[at].Rev != in.Rev {
			return Fair{}, ErrChanged
		}
		in.History = b.Fairs[at].History
	}
	if n := len(in.History); n == 0 || in.History[n-1].Status != in.Status {
		in.History = append(in.History, Change{in.Status, today})
	}
	in.Rev++
	if in.ID == 0 {
		in.ID, in.Rev = b.NextID, 1
		b.NextID++
		b.Fairs = append(b.Fairs, in)
	} else {
		b.Fairs[at] = in
	}
	return in, nil
}

// Remove deletes a fair the maker entered by mistake.
func (b *Book) Remove(id, rev int) error {
	for i, f := range b.Fairs {
		if f.ID == id && f.Rev == rev {
			b.Fairs = append(b.Fairs[:i], b.Fairs[i+1:]...)
			return nil
		}
	}
	return ErrChanged
}

// check tidies the text of f and refuses anything that would make a later
// answer wrong.
func (f *Fair) check(today Date) error {
	f.Name = strings.Join(strings.Fields(f.Name), " ")
	f.City = strings.Join(strings.Fields(f.City), " ")
	f.ApplyAt = strings.TrimSpace(f.ApplyAt)
	if f.Name == "" {
		return errors.New("give the fair a name")
	}
	texts := []string{f.Name, f.City, f.ApplyAt, f.JuryNeeds, f.Notes}
	documents := []Document{}
	for _, d := range f.Documents {
		if d.Name = strings.TrimSpace(d.Name); d.Name != "" {
			documents = append(documents, d)
			texts = append(texts, d.Name)
		}
	}
	f.Documents = documents
	if f.Log != nil {
		texts = append(texts, f.Log.Note)
	}
	for _, t := range texts {
		if utf8.RuneCountInString(t) > 2000 {
			return errors.New("one of the text boxes is too long: keep each under 2,000 characters")
		}
	}
	if len(f.Documents) > 60 {
		return errors.New("the document list is limited to 60 lines")
	}

	for _, d := range []struct {
		value Date
		name  string
	}{
		{f.Starts, "first day"}, {f.Ends, "last day"}, {f.Opens, "applications open"}, {f.Closes, "applications close"},
		{f.SamplesDue, "samples due"}, {f.PayBy, "pay by"},
	} {
		if d.value != "" && !d.value.valid() {
			return fmt.Errorf("%s: %q is not a date between 2000 and 2100", d.name, d.value)
		}
	}
	if (f.Starts == "") != (f.Ends == "") {
		return errors.New("fill in both the first and the last day of the fair, or leave both empty until they are announced")
	}
	if f.Starts != "" {
		if f.Ends < f.Starts {
			return fmt.Errorf("the last day (%s) is before the first day (%s)", f.Ends, f.Starts)
		}
		if f.Starts.Until(f.Ends) >= 120 {
			return fmt.Errorf("the fair runs from %s to %s, more than 120 days: check the year", f.Starts, f.Ends)
		}
		for _, d := range []struct {
			value Date
			name  string
		}{{f.Closes, "applications close"}, {f.SamplesDue, "samples are due"}, {f.PayBy, "the stall fee is due"}} {
			if d.value > f.Ends {
				return fmt.Errorf("%s on %s, after the fair is over (%s): check the dates", d.name, d.value, f.Ends)
			}
		}
	}
	if f.Opens != "" && f.Closes != "" && f.Closes < f.Opens {
		return fmt.Errorf("applications close (%s) before they open (%s)", f.Closes, f.Opens)
	}
	if f.DaysBefore < 0 || f.DaysBefore > 30 || f.DaysAfter < 0 || f.DaysAfter > 30 {
		return errors.New("travel and set-up days must be between 0 and 30")
	}
	switch f.Jury {
	case JuryUnknown, JuryNone, JuryPhotos, JurySamples:
	default:
		return fmt.Errorf("%q is not a way of selecting sellers this tool knows", f.Jury)
	}
	if f.Jury != JurySamples && (f.SamplesDue != "" || f.SamplesSent) {
		return errors.New("a sample date or \"samples sent\" is filled in, but selection is not set to physical samples")
	}
	if statusLabels[f.Status] == "" {
		return fmt.Errorf("%q is not a status this tool knows", f.Status)
	}
	if f.NotReturned != nil && f.Status.live() {
		return errors.New("money not returned is only for a fair marked Not selected or Not going")
	}
	if f.Log != nil {
		if f.Status != Paid {
			return fmt.Errorf("this fair has a sales and cost log, so its status must stay %q", Paid.Label())
		}
		if f.Starts == "" || f.Starts > today {
			return errors.New("sales and costs can be logged once the fair has started: check its dates")
		}
		if f.Log.Leads != nil && (*f.Log.Leads < 0 || *f.Log.Leads > 100000) {
			return errors.New("leads must be a whole number, 0 or more")
		}
	}
	return nil
}
