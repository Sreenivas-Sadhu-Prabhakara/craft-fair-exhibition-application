# Craft Fair & Exhibition Application Tracker

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free software for micro and small businesses in India and the Philippines. Catalog entry MSME-681.

## What it does

- **Next up**: what is late, what is due within 14 days, and which facts are still missing (closing date, sample deadline, date to pay by, documents).
- **Fairs**: one card for each edition of a fair, with its application window, jury and sample needs, documents, stall fee and status (not applied yet, applied, waitlisted, accepted, paid, not selected, not going). Each status change is kept with the day it was recorded.
- **Calendar**: application windows, travel days and fair days, six months at a time.
- **Date clashes**: fairs whose days overlap, or whose travel and set-up days overlap.
- **Which fairs paid**: sales, later orders, leads and costs for each finished fair, ranked by money kept, by money kept for each 100 spent, and by money kept for each day away.
- CSV download of everything, and a print layout.

## Who it's for

Artisans, craft brands and cooperatives who apply to juried craft fairs and government exhibitions, in rupees or pesos.

## The rules it uses

**This tool implements no law, scheme or tax rule, and it prints no fair's dates, fees or conditions.** The rules below are its own, so there is no outside source to cite. Get every date and fee from the organiser, each year.

| Rule | How it works | Where |
|---|---|---|
| Late | A date is late from the day after it. The closing day itself still counts as open. | `internal/fairs/plan.go` |
| Soon | Within 14 days, by this computer's clock. The number is this tool's choice (`SoonDays`). | `internal/fairs/plan.go` |
| Not known | A missing closing date, jury type, sample date, pay-by date or fair date is listed, never treated as nothing due. | `internal/fairs/plan.go` |
| Clash | Two fairs not marked "Not selected" or "Not going" share a day, first and last days included, or their travel and set-up days overlap. Overlaps that are already over are left out. | `internal/fairs/plan.go` |
| Kept | Sales + paid later orders − cost of goods sold − stall − travel and stay − helpers and other. | `internal/fairs/rank.go` |
| Ranked | Only fairs marked paid that are over and have sales and all four costs filled in. Others are listed with the reason. An empty "orders afterwards" box counts as nothing, and says so if you took leads. | `internal/fairs/rank.go` |
| One fair, many years | Editions with the same name and city are combined, ignoring capitals, spaces, punctuation and a year such as 2026 or 2025-26 in the name. Kept per edition is the average. The other two measures divide the totals. | `internal/fairs/rank.go` |
| Kept per 100 | Kept × 100 ÷ (stall + travel and stay + helpers and other). Cost of goods is not in the divisor. Blank when the fair cost nothing. | `internal/fairs/rank.go` |
| Days away | Fair days plus the days before and after. | `internal/fairs/rank.go` |
| Rounding | To the nearest paisa or centavo, halves away from zero. Amounts are whole paise or centavos, never binary floats. | `internal/fairs/values.go` |

## Install and run

You need [Go 1.25 or later](https://go.dev/dl/) to build it.

```sh
git clone https://github.com/sreenivas-sadhu-prabhakara/craft-fair-exhibition-application
cd craft-fair-exhibition-application
go build
./craft-fair-exhibition-application
```

Open <http://127.0.0.1:8080>. Options: `-addr 127.0.0.1:9000` for another port, `-data /path/to/my-fairs-data.json` for another data file.

Tests: `go test ./...`

## Scope and accuracy

What it does not do:

- It does not look up fairs, apply for you, pay, or send anything. It makes no network connection.
- It cannot remind you while it is closed. Open it to see what is due.
- It does not know the closing hour, public holidays or courier times.
- It does not check whether a document you ticked is still valid on the day of the fair.
- It does not work out GST, VAT or income tax. Enter sales without the tax you have to pay on.
- Your own unpaid time is not a cost in the result. Compare "kept per day away" with a day at your workbench.
- One currency for all fairs. Convert costs of a fair abroad yourself.
- A ranking of past fairs does not predict the next season. Fairs with one edition are marked.
- Sales and costs can be edited or deleted. This is a planning tool, not a book of account.
- The CSV layout is this tool's own.

Your data is one JSON file on your computer, readable only by your user account and not encrypted. Anyone who can sign in to that account, administer the computer, or open a copy or backup of the file can read your fairs and sales. Run one copy of the tool per data file: a second copy is detected at the next save, which is refused.

Related tools: [Living-Wage Craft Pricing Calculator](https://github.com/sreenivas-sadhu-prabhakara/living-wage-craft-pricing-calculator) for the cost of goods, [Offline Mela/Bazaar POS](https://github.com/sreenivas-sadhu-prabhakara/offline-mela-bazaar-pos) for sales at the stall.

## Licence

MIT. See [LICENSE](LICENSE).
