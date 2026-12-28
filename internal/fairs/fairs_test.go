package fairs

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"
)

const today = Date("2026-12-22")

func rs(t *testing.T, s string) *Money {
	t.Helper()
	m, err := ParseMoney(s)
	if err != nil {
		t.Fatal(err)
	}
	return &m
}

func book(t *testing.T, fairs ...Fair) *Book {
	t.Helper()
	b := New()
	b.Currency = "INR"
	for _, f := range fairs {
		if f.Jury == "" {
			f.Jury = JuryNone
		}
		if _, err := b.Put(f, today); err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
	}
	return b
}

func fullLog(t *testing.T, sales, later, goods, stall, travel, other string) *Log {
	l := &Log{Sales: rs(t, sales), Goods: rs(t, goods), Stall: rs(t, stall), Travel: rs(t, travel), Other: rs(t, other)}
	if later != "" {
		l.Later = rs(t, later)
	}
	return l
}

func find(actions []Action, part string) *Action {
	for i := range actions {
		if strings.Contains(actions[i].What, part) {
			return &actions[i]
		}
	}
	return nil
}

func TestParseMoney(t *testing.T) {
	good := map[string]Money{"0": 0, "1250": 125000, "1250.5": 125050, " 1,250.50 ": 125050, "1,50,000": 15000000, "150,000": 15000000, "0.07": 7, "1000000000": maxMoney}
	for in, want := range good {
		if got, err := ParseMoney(in); err != nil || got != want {
			t.Errorf("ParseMoney(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "-5", "1,5", "1.234", "12a", "₹500", "1e3", ".5", "1000000000.01", "99999999999999999999", "1,2,3"} {
		if got, err := ParseMoney(in); err == nil {
			t.Errorf("ParseMoney(%q) = %d, want an error", in, got)
		}
	}
	if got := Money(-5).String(); got != "-0.05" {
		t.Errorf("Money(-5) = %s", got)
	}
	var m Money
	if json.Unmarshal([]byte("12.5"), &m) == nil {
		t.Error("a JSON number was accepted as money")
	}
}

func TestDivideRoundsHalvesAwayFromZero(t *testing.T) {
	for _, c := range []struct{ a, b, want int64 }{{5, 2, 3}, {-5, 2, -3}, {4, 3, 1}, {-4, 3, -1}, {0, 7, 0}} {
		if got := divide(c.a, c.b); int64(got) != c.want {
			t.Errorf("divide(%d,%d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

// Hazard 1: a deadline that is missed, miscounted, or simply unknown.
func TestDeadlineIsOpenOnItsLastDayAndLateTheDayAfter(t *testing.T) {
	for _, c := range []struct {
		closes Date
		level  Level
		days   int
	}{{"2026-12-21", Overdue, -1}, {"2026-12-22", Soon, 0}, {"2027-01-05", Soon, 14}, {"2027-01-06", Later, 15}} {
		b := book(t, Fair{Name: "A", Status: Considering, Closes: c.closes, Starts: "2027-03-01", Ends: "2027-03-03"})
		got := b.Actions(today)
		if len(got) != 1 || got[0].Level != c.level || got[0].Days != c.days {
			t.Errorf("closes %s: %+v, want level %s, %d days", c.closes, got, c.level, c.days)
		}
	}
}

func TestMissingFactsAreListedNotSilent(t *testing.T) {
	b := book(t, Fair{Name: "A", Status: Considering, Jury: JuryUnknown})
	got := b.Actions(today)
	for _, want := range []string{"closing date", "jury", "dates are not recorded"} {
		if a := find(got, want); a == nil || a.Level != Unknown {
			t.Errorf("nothing says %q is unknown: %+v", want, got)
		}
	}
	b = book(t, Fair{Name: "A", Status: Applied, Jury: JurySamples, Starts: "2027-03-01", Ends: "2027-03-03"})
	if a := find(b.Actions(today), "samples must reach"); a == nil || a.Level != Unknown {
		t.Error("an unknown sample date is silent")
	}
}

func TestSamplesAndDocumentsStillOwedAfterApplying(t *testing.T) {
	f := Fair{Name: "A", Status: Applied, Jury: JurySamples, SamplesDue: "2026-12-30", Starts: "2027-03-01", Ends: "2027-03-03",
		Documents: []Document{{"Artisan card", true}, {"Photo of stall", false}}}
	got := book(t, f).Actions(today)
	if a := find(got, "Samples must reach"); a == nil || a.Days != 8 || !a.Guess {
		t.Errorf("sample deadline: %+v", a)
	}
	if a := find(got, "1 of 2 documents not ready: Photo of stall"); a == nil {
		t.Errorf("documents: %+v", got)
	}
	f.SamplesSent = true
	if find(book(t, f).Actions(today), "Samples must reach") != nil {
		t.Error("samples already sent are still asked for")
	}
}

func TestActionsAreSortedAndClosedApplicationsAreQuiet(t *testing.T) {
	b := book(t,
		Fair{Name: "Later", Status: Considering, Closes: "2027-05-01", Starts: "2027-06-01", Ends: "2027-06-02"},
		Fair{Name: "Unknown", Status: Considering, Starts: "2027-07-01", Ends: "2027-07-02"},
		Fair{Name: "Late", Status: Considering, Closes: "2026-12-01", Starts: "2027-03-01", Ends: "2027-03-02"},
		Fair{Name: "Soon", Status: Considering, Closes: "2026-12-24", Starts: "2027-04-01", Ends: "2027-04-02"},
		Fair{Name: "No", Status: Rejected, Closes: "2026-12-24"}, Fair{Name: "Off", Status: Withdrawn})
	var names []string
	for _, a := range b.Actions(today) {
		names = append(names, a.Fair)
	}
	if got := strings.Join(names, " "); got != "Late Soon Unknown Later" {
		t.Errorf("order: %s", got)
	}
}

// Hazard 3: "accepted" must not look like a secured stall.
func TestAcceptedStillNeedsPaying(t *testing.T) {
	f := Fair{Name: "A", Status: Accepted, Starts: "2027-03-01", Ends: "2027-03-03", PayBy: "2026-12-20"}
	if a := find(book(t, f).Actions(today), "Pay for the stall"); a == nil || a.Level != Overdue {
		t.Errorf("late stall fee: %+v", a)
	}
	f.PayBy = ""
	if a := find(book(t, f).Actions(today), "given away until you pay"); a == nil || a.Level != Unknown {
		t.Errorf("unknown pay-by date: %+v", a)
	}
}

func TestStaleStatusAndMissingLogAreChased(t *testing.T) {
	b := book(t, Fair{Name: "A", Status: Applied, Starts: "2026-12-22", Ends: "2026-12-24"})
	if a := find(b.Actions(today), "has started and this still says"); a == nil {
		t.Error("a started fair with an old status is silent")
	}
	past := Fair{Name: "B", Status: Paid, Starts: "2026-12-01", Ends: "2026-12-03"}
	if find(book(t, past).Actions(today), "record its sales") == nil {
		t.Error("a finished fair without a log is silent")
	}
	past.Log = fullLog(t, "10", "", "1", "1", "1", "1")
	past.Log.Travel = nil
	if find(book(t, past).Actions(today), "Still empty: travel and stay") == nil {
		t.Error("an incomplete log is silent")
	}
}

// Hazard 2: clashes missed because of edges, travel days or missing dates.
func TestClashes(t *testing.T) {
	a := Fair{Name: "A", Status: Paid, Starts: "2027-02-01", Ends: "2027-02-10", Confirmed: true}
	for _, c := range []struct {
		name          string
		starts, ends  Date
		before, after int
		status        Status
		found, travel bool
		severity      string
		from, to      Date
	}{
		{"same last day", "2027-02-10", "2027-02-12", 0, 0, Accepted, true, false, "booked", "2027-02-10", "2027-02-10"},
		{"inside", "2027-02-03", "2027-02-04", 0, 0, Applied, true, false, "possible", "2027-02-03", "2027-02-04"},
		{"next day", "2027-02-11", "2027-02-12", 0, 0, Paid, false, false, "", "", ""},
		{"next day with travel", "2027-02-11", "2027-02-12", 1, 0, Waitlisted, true, true, "possible", "2027-02-10", "2027-02-10"},
		{"before, travel home", "2027-01-28", "2027-01-31", 0, 2, Considering, true, true, "note", "2027-02-01", "2027-02-02"},
		{"rejected", "2027-02-03", "2027-02-04", 0, 0, Rejected, false, false, "", "", ""},
	} {
		b := book(t, a, Fair{Name: "B", Status: c.status, Starts: c.starts, Ends: c.ends, DaysBefore: c.before, DaysAfter: c.after})
		got, _ := b.Clashes(today)
		if (len(got) == 1) != c.found {
			t.Errorf("%s: %+v", c.name, got)
			continue
		}
		if c.found && (got[0].Travel != c.travel || got[0].Severity != c.severity || got[0].From != c.from || got[0].To != c.to) {
			t.Errorf("%s: %+v", c.name, got[0])
		}
		if c.found && !strings.Contains(got[0].Says, "not confirmed") {
			t.Errorf("%s: does not say that B's dates are a guess", c.name)
		}
	}
}

func TestPossibleClashNamesTheFairThatSaidYes(t *testing.T) {
	b := book(t, Fair{Name: "Yes", Status: Accepted, Starts: "2027-02-01", Ends: "2027-02-03"},
		Fair{Name: "Maybe", Status: Applied, Starts: "2027-02-02", Ends: "2027-02-04"})
	got, _ := b.Clashes(today)
	if len(got) != 1 || !strings.HasPrefix(got[0].Says, "Yes has accepted you. If Maybe also") {
		t.Errorf("%+v", got)
	}
}

func TestFairsWithoutDatesAreNamedAsUnchecked(t *testing.T) {
	b := book(t, Fair{Name: "A", Status: Applied}, Fair{Name: "B", Status: Withdrawn}, Fair{Name: "C", Status: Paid, Starts: "2026-12-01", Ends: "2026-12-04"},
		Fair{Name: "D", Status: Paid, Starts: "2026-12-02", Ends: "2026-12-05"})
	clashes, unchecked := b.Clashes(today)
	if len(clashes) != 0 || len(unchecked) != 1 || unchecked[0] != "A" {
		t.Errorf("clashes %+v, unchecked %v", clashes, unchecked)
	}
}

// Hazard 4: sales shown as profit, and blanks counted as nought.
func TestResultTakesOffGoodsAndRefusesBlanks(t *testing.T) {
	f := Fair{Name: "A", Status: Paid, Starts: "2026-11-05", Ends: "2026-11-09", DaysBefore: 1, DaysAfter: 1,
		Log: fullLog(t, "82000", "15000", "38800", "12000", "9500", "4500")}
	r := book(t, f).Rank(today)
	// 97,000 - 38,800 - 26,000 = 32,200 over 7 days: 4,600 a day, 123.846.. per 100.
	row := r.Rows[0]
	if row.Kept != 3220000 || row.PerDay != 460000 || *row.Per100 != 12385 || row.Total.Days != 7 {
		t.Errorf("%+v per100 %v", row, *row.Per100)
	}
	for name, clear := range map[string]func(*Log){
		"sales at the fair": func(l *Log) { l.Sales = nil }, "cost of the goods sold": func(l *Log) { l.Goods = nil }, "stall cost": func(l *Log) { l.Stall = nil },
		"travel and stay": func(l *Log) { l.Travel = nil }, "helpers and other costs": func(l *Log) { l.Other = nil },
	} {
		f.Log = fullLog(t, "1", "1", "1", "1", "1", "1")
		clear(f.Log)
		r := book(t, f).Rank(today)
		if len(r.Rows) != 0 || len(r.LeftOut) != 1 || !strings.Contains(r.LeftOut[0].Why, name) || r.Finished != 1 || r.Counted != 0 {
			t.Errorf("without %s: %+v", name, r)
		}
	}
}

// Hazard 5: a ranking built on split, unfinished or single editions.
func TestRankingJoinsEditionsAndSaysHowThinItIs(t *testing.T) {
	b := book(t,
		// 10,000 kept, then 5,000 lost: 2,500 an edition on fair costs of 20,000.
		Fair{Name: "Winter Bazaar 2024", City: "Delhi", Status: Paid, Starts: "2024-12-01", Ends: "2024-12-04", Log: fullLog(t, "40000", "", "20000", "5000", "4000", "1000")},
		Fair{Name: "winter  bazaar 2025-26", City: "delhi", Status: Paid, Starts: "2025-12-01", Ends: "2025-12-04", Log: fullLog(t, "10000", "", "5000", "5000", "4000", "1000")},
		// 3,000 kept in one day on 1,000 of costs.
		Fair{Name: "Small Haat", City: "Pune", Status: Paid, Starts: "2026-01-10", Ends: "2026-01-10", Log: fullLog(t, "6000", "", "2000", "500", "500", "0")},
		// Free and at a loss.
		Fair{Name: "Free Mela", Status: Paid, Starts: "2026-02-10", Ends: "2026-02-10", Log: fullLog(t, "100", "", "150", "0", "0", "0")},
		Fair{Name: "Running", Status: Paid, Starts: "2026-12-20", Ends: "2026-12-22", Log: fullLog(t, "999999", "", "0", "0", "0", "0")},
		Fair{Name: "Winter Bazaar", City: "Delhi", Status: Withdrawn, Starts: "2026-12-01", Ends: "2026-12-04", NotReturned: rs(t, "750")},
		Fair{Name: "Refused", Status: Rejected},
	)
	r := b.Rank(today)
	if len(r.Rows) != 3 || r.Finished != 4 || r.Counted != 4 {
		t.Fatalf("%+v", r)
	}
	small, winter, free := r.Rows[0], r.Rows[1], r.Rows[2]
	if small.Name != "Small Haat" || small.Kept != 300000 || *small.Per100 != 30000 || small.Rank100 != 1 || small.RankDay != 1 || !strings.Contains(small.Notes[0], "One edition only") {
		t.Errorf("small: %+v", small)
	}
	if winter.Name != "winter bazaar" || strings.Join(winter.Years, " ") != "2024 2025" || winter.Kept != 250000 || *winter.Per100 != 2500 || winter.PerDay != 62500 || winter.Rank100 != 2 {
		t.Errorf("winter: %+v", winter)
	}
	if len(winter.Notes) != 2 || winter.Notes[0] != "2025: this edition lost INR 5000.00, which the average per edition hides." || !strings.Contains(winter.Notes[1], "money lost") {
		t.Errorf("winter notes: %v", winter.Notes)
	}
	if free.Kept != -5000 || free.Per100 != nil || free.Rank100 != 0 || free.RankKept != 3 {
		t.Errorf("free: %+v", free)
	}
	if small.Leads != nil {
		t.Errorf("leads that were never recorded read as %d", *small.Leads)
	}
	if len(r.LeftOut) != 1 || r.LeftOut[0].Name != "Running" {
		t.Errorf("left out: %+v", r.LeftOut)
	}
	if r.Lost != 75000 || len(r.NotDone) != 2 || r.NotDone[0].Name != "Refused" || r.NotDone[0].Why == "" {
		t.Errorf("not done: %+v lost %v", r.NotDone, r.Lost)
	}
}

// Hazard (review): a fair that kept 17,999.50 one year and lost 1,500 the next
// ranked first as "Kept money", with nothing to say the latest edition lost.
func TestAveragingDoesNotHideALosingEdition(t *testing.T) {
	b := book(t,
		Fair{Name: "Winter Craft Bazaar 2025", City: "Pune", Status: Paid, Starts: "2025-12-12", Ends: "2025-12-14", Log: fullLog(t, "48,500", "6000", "21000", "9500", "4200", "1800.50")},
		Fair{Name: "winter craft bazaar 2026", City: "pune", Status: Paid, Starts: "2026-12-11", Ends: "2026-12-13", Log: fullLog(t, "30000", "", "15000", "11000", "4500", "1000")},
		Fair{Name: "One Loss", Status: Paid, Starts: "2026-02-10", Ends: "2026-02-10", Log: fullLog(t, "100", "", "150", "0", "0", "0")},
	)
	rows := b.Rank(today).Rows
	// (17,999.50 - 1,500) / 2 = 8,249.75 an edition.
	if rows[0].Kept != 824975 || len(rows[0].Notes) != 1 || rows[0].Notes[0] != "2026: this edition lost INR 1500.00, which the average per edition hides." {
		t.Fatalf("%+v", rows[0])
	}
	for _, n := range rows[1].Notes { // one edition: its own result already says it lost
		if strings.Contains(n, "average") {
			t.Errorf("single edition got %q", n)
		}
	}
}

func TestEqualResultsShareARank(t *testing.T) {
	var all []Fair
	for _, n := range []string{"A", "B", "C"} {
		sales := "200"
		if n == "C" {
			sales = "150"
		}
		all = append(all, Fair{Name: n, Status: Paid, Starts: "2026-01-10", Ends: "2026-01-10", Log: fullLog(t, sales, "", "50", "50", "0", "0")})
	}
	r := book(t, all...).Rank(today)
	if r.Rows[0].RankKept != 1 || r.Rows[1].RankKept != 1 || r.Rows[2].RankKept != 3 {
		t.Errorf("%+v", r.Rows)
	}
}

// Hazard 6: leads counted as money.
func TestLeadsAreNeverMoney(t *testing.T) {
	f := Fair{Name: "A", Status: Paid, Starts: "2026-11-05", Ends: "2026-11-05", Log: fullLog(t, "100", "", "50", "50", "0", "0")}
	leads := 40
	f.Log.Leads = &leads
	row := book(t, f).Rank(today).Rows[0]
	if row.Kept != 0 || *row.Leads != 40 || !strings.Contains(strings.Join(row.Notes, " "), "40 leads and no later orders") {
		t.Errorf("%+v", row)
	}
}

func TestPutRefusesWhatWouldMislead(t *testing.T) {
	base := Fair{Name: "A", Status: Paid, Jury: JuryNone, Starts: "2026-11-05", Ends: "2026-11-09"}
	bad := map[string]func(*Fair){
		"no name":                func(f *Fair) { f.Name = "  " },
		"ends before start":      func(f *Fair) { f.Ends = "2026-11-04" },
		"one date only":          func(f *Fair) { f.Ends = "" },
		"wrong year":             func(f *Fair) { f.Ends = "2027-11-09" },
		"impossible date":        func(f *Fair) { f.Closes = "2026-02-30" },
		"closes before it opens": func(f *Fair) { f.Opens, f.Closes = "2026-10-02", "2026-10-01" },
		"closes after the fair":  func(f *Fair) { f.Closes = "2026-11-10" },
		"unknown status":         func(f *Fair) { f.Status = "" },
		"unknown jury":           func(f *Fair) { f.Jury = "maybe" },
		"samples without a jury": func(f *Fair) { f.SamplesSent = true },
		"negative travel":        func(f *Fair) { f.DaysBefore = -1 },
		"log on unpaid":          func(f *Fair) { f.Status, f.Log = Accepted, &Log{} },
		"log before it starts":   func(f *Fair) { f.Starts, f.Ends, f.Log = "2026-12-23", "2026-12-24", &Log{} },
		"negative leads":         func(f *Fair) { n := -1; f.Log = &Log{Leads: &n} },
		"loss on a live fair":    func(f *Fair) { f.NotReturned = rs(t, "5") },
	}
	for name, spoil := range bad {
		f := base
		spoil(&f)
		b := book(t)
		if _, err := b.Put(f, today); err == nil || len(b.Fairs) != 0 {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestDuplicatesStaleEditsAndHistory(t *testing.T) {
	b := book(t, Fair{Name: "Haat 2027", City: "Pune", Status: Considering, Starts: "2027-03-01", Ends: "2027-03-03"})
	if _, err := b.Put(Fair{Name: "haat", City: "pune", Status: Applied, Jury: JuryNone, Starts: "2027-03-01", Ends: "2027-03-03"}, today); err == nil {
		t.Error("the same edition was recorded twice")
	}
	if _, err := b.Put(Fair{Name: "Haat.", City: "Pune ", Status: Applied, Jury: JuryNone, Starts: "2027-03-01", Ends: "2027-03-03"}, today); err == nil {
		t.Error("the same edition typed with a full stop was recorded twice")
	}
	if matchKey("Sikat-Pinoy") != matchKey("sikat pinoy") || matchKey("दिल्ली हाट") == matchKey("दलल हट") {
		t.Errorf("look-alike names: %q %q %q", matchKey("Sikat-Pinoy"), matchKey("sikat pinoy"), matchKey("दिल्ली हाट"))
	}
	f := b.Fairs[0]
	f.Status = Applied
	f.History = []Change{{Paid, "2020-01-01"}} // what a client sends as history is ignored
	saved, err := b.Put(f, "2026-12-23")
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.History) != 2 || saved.History[0] != (Change{Considering, today}) || saved.History[1] != (Change{Applied, "2026-12-23"}) {
		t.Errorf("history: %+v", saved.History)
	}
	if _, err := b.Put(f, today); err != ErrChanged {
		t.Errorf("a stale edit gave %v", err)
	}
	if err := b.Remove(f.ID, f.Rev); err != ErrChanged {
		t.Errorf("a stale delete gave %v", err)
	}
	if err := b.Remove(saved.ID, saved.Rev); err != nil || len(b.Fairs) != 0 {
		t.Errorf("delete: %v", err)
	}
}

func TestCurrencyCannotRelabelAmounts(t *testing.T) {
	b := New()
	f := Fair{Name: "A", Status: Applied, Jury: JuryNone, StallFee: rs(t, "100")}
	if _, err := b.Put(f, today); err == nil {
		t.Error("an amount was accepted with no currency")
	}
	if b.SetCurrency("USD") == nil || b.SetCurrency("PHP") != nil {
		t.Error("currency choice")
	}
	if _, err := b.Put(f, today); err != nil {
		t.Fatal(err)
	}
	if b.SetCurrency("INR") == nil || b.Currency != "PHP" {
		t.Error("pesos were relabelled as rupees")
	}
}

func TestCSV(t *testing.T) {
	b := book(t, Fair{Name: "=HYPERLINK(1)", City: "Jaipur, Rajasthan", Status: Paid, Starts: "2026-11-05", Ends: "2026-11-05", Log: fullLog(t, "100", "", "50", "80", "0", "0")},
		Fair{Name: "Empty", Status: Paid, Starts: "2026-11-06", Ends: "2026-11-06"})
	var out bytes.Buffer
	if err := b.WriteCSV(&out, today); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(out.String(), "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("%v %v", rows, err)
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	if rows[1][0] != "'=HYPERLINK(1)" || rows[1][col["Kept INR"]] != "-30.00" || rows[1][col["Later orders INR"]] != "" {
		t.Errorf("%q", rows[1])
	}
	if rows[2][col["Kept INR"]] != "" || rows[2][col["Why no result"]] == "" {
		t.Errorf("%q", rows[2])
	}
}
