package fairs

import (
	"fmt"
	"sort"
	"strings"
)

// Result is what one finished edition left the maker with.
type Result struct {
	Income    Money `json:"income"`    // at the stall plus paid orders afterwards
	Goods     Money `json:"goods"`     // cost of the goods sold
	FairCosts Money `json:"fairCosts"` // stall, travel, helpers and the rest
	Kept      Money `json:"kept"`      // Income - Goods - FairCosts
	Days      int   `json:"days"`      // fair days plus travel and set-up days
}

// Result works out one edition, or ok=false with the reason it cannot.
func (f Fair) Result(today Date) (r Result, why string, ok bool) {
	switch {
	case f.Ends >= today:
		return r, "the fair is not over yet", false
	case f.Log == nil:
		return r, "no sales or costs recorded", false
	case len(f.Log.Missing()) > 0:
		return r, "still empty: " + strings.Join(f.Log.Missing(), ", "), false
	}
	l := f.Log
	r.Income = *l.Sales
	if l.Later != nil {
		r.Income += *l.Later
	}
	r.Goods = *l.Goods
	r.FairCosts = *l.Stall + *l.Travel + *l.Other
	r.Kept = r.Income - r.Goods - r.FairCosts
	r.Days = f.Starts.Until(f.Ends) + 1 + f.DaysBefore + f.DaysAfter
	return r, "", true
}

// Row is one fair across every finished edition with a complete log.
type Row struct {
	Name     string   `json:"name"`
	City     string   `json:"city"`
	Years    []string `json:"years"`
	Total    Result   `json:"total"`
	Kept     Money    `json:"kept"`       // average per edition
	Per100   *Money   `json:"per100"`     // kept for each 100 of fair costs; nil when the fair cost nothing
	PerDay   Money    `json:"perDay"`     // kept for each day away
	Leads    *int     `json:"leads"`      // total contacts taken; nil when never recorded
	RankKept int      `json:"rankKept"`   // 1 is best; equal figures share a rank
	Rank100  int      `json:"rankPer100"` // 0 when Per100 is nil
	RankDay  int      `json:"rankPerDay"`
	Notes    []string `json:"notes"`
}

// LeftOut is a fair that is not in the ranking, and why.
type LeftOut struct {
	FairID int    `json:"fairId"`
	Name   string `json:"name"`
	Starts Date   `json:"starts"`
	Why    string `json:"why"`
}

// Ranking is the post-season answer, with everything it does not cover.
type Ranking struct {
	Rows     []Row     `json:"rows"`
	Finished int       `json:"finished"` // paid fairs that are over
	Counted  int       `json:"counted"`  // of those, how many the rows cover
	LeftOut  []LeftOut `json:"leftOut"`
	NotDone  []LeftOut `json:"notDone"` // editions applied for and not done
	Lost     Money     `json:"lost"`    // money not returned on those
}

// Rank compares the fairs the maker has done.
func (b *Book) Rank(today Date) Ranking {
	out := Ranking{Rows: []Row{}, LeftOut: []LeftOut{}, NotDone: []LeftOut{}}
	fairs := append([]Fair(nil), b.Fairs...)
	sort.SliceStable(fairs, func(i, j int) bool { return fairs[i].Starts < fairs[j].Starts })

	rows, lost, order := map[string]*Row{}, map[string]Money{}, []string{}
	losses := map[string][]string{} // editions that lost money, which an average would hide
	for _, f := range fairs {
		key := f.seriesKey()
		if !f.Status.live() {
			if !f.everApplied() {
				continue
			}
			why := "amount not returned to you is not recorded"
			if f.NotReturned != nil {
				why = ""
				out.Lost += *f.NotReturned
				lost[key] += *f.NotReturned
			}
			out.NotDone = append(out.NotDone, LeftOut{f.ID, f.Name, f.Starts, why})
			continue
		}
		if f.Status != Paid || f.Starts == "" || f.Starts > today {
			continue
		}
		if f.Ends < today {
			out.Finished++
		}
		r, why, ok := f.Result(today)
		if !ok {
			out.LeftOut = append(out.LeftOut, LeftOut{f.ID, f.Name, f.Starts, why})
			continue
		}
		out.Counted++
		if r.Kept < 0 {
			losses[key] = append(losses[key], fmt.Sprintf("%s: this edition lost %s %s, which the average per edition hides.", f.Starts[:4], b.Currency, (-r.Kept).String()))
		}
		row := rows[key]
		if row == nil {
			row = &Row{Notes: []string{}}
			rows[key], order = row, append(order, key)
		}
		row.Name, row.City = f.series(), f.City
		row.Years = append(row.Years, string(f.Starts[:4]))
		row.Total.Income += r.Income
		row.Total.Goods += r.Goods
		row.Total.FairCosts += r.FairCosts
		row.Total.Kept += r.Kept
		row.Total.Days += r.Days
		if f.Log.Leads != nil {
			leads := *f.Log.Leads
			if row.Leads != nil {
				leads += *row.Leads
			}
			row.Leads = &leads
			if *f.Log.Leads > 0 && f.Log.Later == nil {
				row.Notes = append(row.Notes, fmt.Sprintf("%s: %d leads and no later orders recorded, so none of them are counted as money.", f.Starts[:4], *f.Log.Leads))
			}
		}
	}

	for _, key := range order {
		row := rows[key]
		row.Kept = divide(int64(row.Total.Kept), int64(len(row.Years)))
		row.PerDay = divide(int64(row.Total.Kept), int64(row.Total.Days))
		if row.Total.FairCosts > 0 {
			per := divide(int64(row.Total.Kept)*100_00, int64(row.Total.FairCosts))
			row.Per100 = &per
		}
		if len(row.Years) == 1 {
			row.Notes = append([]string{"One edition only: one good or bad year is weak evidence."}, row.Notes...)
		}
		if len(row.Years) > 1 {
			row.Notes = append(row.Notes, losses[key]...)
		}
		if lost[key] > 0 {
			row.Notes = append(row.Notes, "The figures leave out money lost on an edition you did not do: see below.")
		}
		out.Rows = append(out.Rows, *row)
	}
	for i := range out.Rows {
		me := &out.Rows[i]
		me.RankKept, me.RankDay = 1, 1
		if me.Per100 != nil {
			me.Rank100 = 1
		}
		for _, other := range out.Rows {
			if other.Kept > me.Kept {
				me.RankKept++
			}
			if other.PerDay > me.PerDay {
				me.RankDay++
			}
			if me.Per100 != nil && other.Per100 != nil && *other.Per100 > *me.Per100 {
				me.Rank100++
			}
		}
	}
	sort.SliceStable(out.Rows, func(i, j int) bool { return out.Rows[i].RankKept < out.Rows[j].RankKept })
	return out
}

func (f Fair) everApplied() bool {
	for _, c := range f.History {
		if c.Status != Considering && c.Status != Withdrawn {
			return true
		}
	}
	return f.NotReturned != nil
}
