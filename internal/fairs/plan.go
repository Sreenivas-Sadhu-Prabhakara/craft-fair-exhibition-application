package fairs

import (
	"fmt"
	"sort"
	"strings"
)

// SoonDays is this tool's own idea of "soon". It is not any organiser's rule.
const SoonDays = 14

// Level says how pressing an action is.
type Level string

const (
	Overdue Level = "overdue"
	Soon    Level = "soon"
	Unknown Level = "unknown" // a fact is missing, so the tool cannot watch it
	Later   Level = "later"
)

var levelOrder = map[Level]int{Overdue: 0, Soon: 1, Unknown: 2, Later: 3}

// Action is one thing the maker has to do or find out.
type Action struct {
	FairID int    `json:"fairId"`
	Fair   string `json:"fair"`
	What   string `json:"what"`
	Due    Date   `json:"due"`
	Days   int    `json:"days"` // from today to Due; negative is late
	Level  Level  `json:"level"`
	Guess  bool   `json:"guess"` // the date is not confirmed by the organiser
}

// Actions lists what every live application needs next, most pressing first.
func (b *Book) Actions(today Date) []Action {
	out := []Action{}
	for _, f := range b.Fairs {
		out = append(out, f.actions(today)...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if a, b := levelOrder[out[i].Level], levelOrder[out[j].Level]; a != b {
			return a < b
		}
		return out[i].Due < out[j].Due
	})
	return out
}

func (f Fair) actions(today Date) []Action {
	var out []Action
	unknown := func(what string) {
		out = append(out, Action{FairID: f.ID, Fair: f.Name, What: what, Level: Unknown})
	}
	due := func(on Date, what string) {
		days := today.Until(on)
		level := Later
		if days < 0 {
			level = Overdue
		} else if days <= SoonDays {
			level = Soon
		}
		out = append(out, Action{f.ID, f.Name, what, on, days, level, !f.Confirmed})
	}

	if !f.Status.live() {
		return nil
	}
	if f.Status == Paid && f.Ends != "" && f.Ends < today {
		if f.Log == nil {
			due(f.Ends, "The fair is over: record its sales and costs")
		} else if missing := f.Log.Missing(); len(missing) > 0 {
			due(f.Ends, "Finish the sales and cost log. Still empty: "+strings.Join(missing, ", "))
		}
		return out
	}
	if f.Status != Paid && f.Starts != "" && f.Starts <= today {
		due(f.Starts, fmt.Sprintf("The fair has started and this still says %q: update the status", f.Status.Label()))
		return out
	}

	if f.Starts == "" {
		unknown("The fair's dates are not recorded, so it cannot be checked for clashes")
	}
	if f.Status == Considering {
		if f.Opens > today {
			due(f.Opens, "Applications open")
		}
		switch {
		case f.Closes == "":
			unknown("The closing date for applications is not recorded: ask the organiser")
		case f.Closes < today:
			due(f.Closes, "Applications closed and you have not marked this as applied. Update the status, or ask if they take late entries")
		default:
			due(f.Closes, "Apply. "+f.documentsLeft())
		}
		if f.Jury == JuryUnknown {
			unknown("Whether there is a jury or a sample to send is not recorded: ask the organiser")
		}
	} else if !f.documentsReady() && f.Starts != "" {
		due(f.Starts, "Before the fair starts: "+f.documentsLeft())
	} else if !f.documentsReady() {
		unknown(f.documentsLeft())
	}
	// Samples can still be owed after the form is in, but not once the answer is yes.
	if f.Jury == JurySamples && !f.SamplesSent && !f.Status.committed() {
		if f.SamplesDue == "" {
			unknown("The date samples must reach the jury is not recorded: ask the organiser")
		} else {
			due(f.SamplesDue, "Samples must reach the jury: allow for the courier")
		}
	}
	if f.Status == Accepted {
		if f.PayBy == "" {
			unknown("Accepted, but the date to pay by is not recorded. The stall can be given away until you pay: ask the organiser")
		} else {
			due(f.PayBy, "Pay for the stall. Accepted is not yet confirmed")
		}
	}
	if f.Status == Paid && f.Starts > today {
		due(f.Starts, "The fair starts")
	}
	return out
}

func (f Fair) documentsReady() bool {
	for _, d := range f.Documents {
		if !d.Ready {
			return false
		}
	}
	return true
}

func (f Fair) documentsLeft() string {
	if len(f.Documents) == 0 {
		return "No document list is recorded"
	}
	var left []string
	for _, d := range f.Documents {
		if !d.Ready {
			left = append(left, d.Name)
		}
	}
	if len(left) == 0 {
		return "All listed documents are ticked"
	}
	return fmt.Sprintf("%d of %d documents not ready: %s", len(left), len(f.Documents), strings.Join(left, ", "))
}

// Clash is two live fairs that need the maker on the same days.
type Clash struct {
	Fairs    [2]int `json:"fairs"`
	Names    string `json:"names"`
	From     Date   `json:"from"`
	To       Date   `json:"to"`
	Travel   bool   `json:"travel"` // only the travel or set-up days overlap
	Severity string `json:"severity"`
	Says     string `json:"says"`
}

// Clashes compares every pair of live fairs, travel and set-up days included.
// The second result names the fairs that could not be compared at all.
func (b *Book) Clashes(today Date) ([]Clash, []string) {
	clashes, unchecked := []Clash{}, []string{}
	var dated []Fair
	for _, f := range b.Fairs {
		if !f.Status.live() {
			continue
		}
		if f.Starts == "" {
			unchecked = append(unchecked, f.Name)
			continue
		}
		dated = append(dated, f)
	}
	sort.SliceStable(dated, func(i, j int) bool { return dated[i].Starts < dated[j].Starts })
	for i, a := range dated {
		for _, c := range dated[i+1:] {
			from, to := later(a.Starts, c.Starts), earlier(a.Ends, c.Ends)
			travel := from > to
			if travel {
				from = later(a.Starts.Add(-a.DaysBefore), c.Starts.Add(-c.DaysBefore))
				to = earlier(a.Ends.Add(a.DaysAfter), c.Ends.Add(c.DaysAfter))
			}
			if from > to || to < today {
				continue
			}
			x := Clash{Fairs: [2]int{a.ID, c.ID}, Names: a.Name + " and " + c.Name, From: from, To: to, Travel: travel}
			x.Severity, x.Says = weigh(a, c)
			if !a.Confirmed || !c.Confirmed {
				x.Says += " At least one set of dates is not confirmed by the organiser."
			}
			clashes = append(clashes, x)
		}
	}
	rank := map[string]int{"booked": 0, "possible": 1, "note": 2}
	sort.SliceStable(clashes, func(i, j int) bool { return rank[clashes[i].Severity] < rank[clashes[j].Severity] })
	return clashes, unchecked
}

func weigh(a, c Fair) (severity, says string) {
	if a.Status.committed() && c.Status.committed() {
		return "booked", "Both have accepted you. Unless you have two teams, give one up while its fee can still be returned."
	}
	if a.Status == Considering || c.Status == Considering {
		return "note", "You have not applied to both yet. Decide before you pay a second application fee."
	}
	if a.Status.committed() {
		a, c = c, a
	}
	if c.Status.committed() {
		return "possible", fmt.Sprintf("%s has accepted you. If %s also says yes, you will have to choose.", c.Name, a.Name)
	}
	return "possible", "You have applied to both. If both say yes, you will have to choose."
}
