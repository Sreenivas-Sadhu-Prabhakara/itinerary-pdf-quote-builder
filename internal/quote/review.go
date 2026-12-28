package quote

import (
	"fmt"
	"strings"
	"time"
)

// The review is what the operator reads before they send anything.
//
// Inclusions and exclusions are the dispute surface of a tour quote. The
// argument on the third evening is never about the itinerary — it is about
// whether the entrance fees were in it. So this file looks for the gaps that
// become that argument: an item nobody classified, the same thing promised and
// excluded in one document, a day with no price against it, a per-guest rate
// multiplied by a group that has nobody in it.
//
// A finding is never silent and never fatal. The operator decides; the tool
// makes sure they decide knowingly.

// Severity orders the findings.
type Severity string

const (
	// Blocking stops the quote being a finished document at all: it is the
	// unverified tax line, and the document stays stamped DRAFT.
	Blocking Severity = "blocking"
	// MustResolve is a gap that will be argued about if it is sent as it is.
	MustResolve Severity = "must-resolve"
	// Advisory is worth a look before sending.
	Advisory Severity = "advisory"
)

// Rank orders findings worst-first for display.
func (s Severity) Rank() int {
	switch s {
	case Blocking:
		return 0
	case MustResolve:
		return 1
	default:
		return 2
	}
}

// Finding is one thing to look at before sending.
type Finding struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Where    string   `json:"where"`
	Message  string   `json:"message"`
	Action   string   `json:"action"`
}

// staleConfirmationDays is this tool's own convention, not a rule from
// anywhere: a tax figure confirmed more than a quarter ago is worth checking
// again, because both the collection provisions this tool names have been
// amended inside that span before now.
const staleConfirmationDays = 90

// Review walks a quote and its built document and returns the findings,
// worst first. It is a pure function: the same quote on the same day always
// produces the same findings.
func Review(q Quote, doc Document, now time.Time) []Finding {
	findings := []Finding{}
	add := func(f Finding) { findings = append(findings, f) }

	// ---- the tax line, which is the one blocking finding ----
	switch doc.Totals.Tax.State {
	case TaxNotComputed:
		detail := strings.Join(doc.Totals.Tax.Blockers, " ")
		if detail == "" {
			detail = "The figures are not confirmed."
		}
		add(Finding{
			Code: "tax-unverified", Severity: Blocking,
			Where:   doc.Totals.Tax.Label,
			Message: "The statutory tax line is not computed, so it is not in the total and this quote is stamped DRAFT. " + detail,
			Action:  "Enter the rate or per-passenger amount, name the circular or issuance it came from and the date it took effect, then confirm it. The companion travel-tax quoter at " + TaxToolURL + " is the tool that works the figure out.",
		})
	case TaxComputed:
		// Figures dated before the 2025 Act are the 1961 Act's (5% / 20% with a
		// threshold); the amount is left as confirmed, but it is named here.
		if q.Tax.Regime == TaxTCS && q.Tax.EffectiveFrom != "" && !tcsUnder2025Act(q.Tax.EffectiveFrom) && tcsUnder2025Act(doc.PreparedOn) {
			add(Finding{
				Code: "tax-figures-before-2025-act", Severity: MustResolve,
				Where:   doc.Totals.Tax.Label,
				Message: fmt.Sprintf("These TCS figures took effect on %s, under section 206C(1G) of the Income-tax Act, 1961. From %s TCS on an overseas tour programme package is under section 394 of the Income-tax Act, 2025: 2%% of the whole package price from the first rupee, with no threshold (5%% without a valid PAN), as checked on 22 December 2026. The figures on this quote are still the ones confirmed, and have not been changed.", q.Tax.EffectiveFrom, IncomeTaxAct2025From),
				Action:  "If the guest pays on or after 1 April 2026, enter the current rate with “no threshold”, its source and effective date, and confirm it. Keep the old figures only for a payment received or debited before 1 April 2026.",
			})
		}
		if q.Tax.ConfirmedOn != "" {
			if confirmed, err := time.Parse("2006-01-02", q.Tax.ConfirmedOn); err == nil {
				if days := int(now.Sub(confirmed).Hours() / 24); days > staleConfirmationDays {
					add(Finding{
						Code: "tax-confirmation-stale", Severity: Advisory,
						Where:   doc.Totals.Tax.Label,
						Message: fmt.Sprintf("These tax figures were confirmed %d days ago, on %s. Both of the charges this tool names have been amended inside a shorter span than that.", days, q.Tax.ConfirmedOn),
						Action:  "Check the current figure before you send this quote, and confirm it again.",
					})
				}
			}
		}
	}

	// ---- coverage: the three states ----
	includedLabels := map[string][]string{}
	excludedLabels := map[string][]string{}
	for _, day := range doc.Days {
		for _, item := range day.NotAddressed {
			add(Finding{
				Code: "item-not-addressed", Severity: MustResolve,
				Where:   day.DayLabel + " — " + item.Label,
				Message: "This item says neither included nor not included. Sent as it is, it is the gap the guest argues about: they will read it as included and you will not have meant it.",
				Action:  "Mark it included or not included. If it genuinely does not belong on this quote, delete it rather than leaving it unaddressed.",
			})
		}
		for _, item := range day.Included {
			key := normaliseLabel(item.Label)
			includedLabels[key] = append(includedLabels[key], day.DayLabel)
		}
		for _, item := range day.Excluded {
			key := normaliseLabel(item.Label)
			excludedLabels[key] = append(excludedLabels[key], day.DayLabel)
		}
	}
	for key, whereIncluded := range includedLabels {
		whereExcluded, clash := excludedLabels[key]
		if !clash {
			continue
		}
		add(Finding{
			Code: "include-exclude-conflict", Severity: MustResolve,
			Where: key,
			Message: fmt.Sprintf("This quote says the same thing is included (%s) and not included (%s). One of the two is wrong, and whichever the guest read first is the one they will hold you to.",
				strings.Join(dedupe(whereIncluded), ", "), strings.Join(dedupe(whereExcluded), ", ")),
			Action: "Decide which it is. If it is included on some days and not on others, say so in the item label — “lunch on touring days” — so the two lines do not read as a contradiction.",
		})
	}

	// ---- the price lines ----
	for _, line := range doc.Lines {
		switch {
		case line.Basis == PerPax && line.PaxCount == 0:
			add(Finding{
				Code: "per-pax-no-guests", Severity: MustResolve,
				Where:   line.DayLabel + " — " + line.Label,
				Message: fmt.Sprintf("This is a per-guest rate of %s charged to a group with nobody in it, so it prices at nothing and silently drops out of the total.", line.UnitAmount),
				Action:  "Either change the party so the guests are on the quote, or change the line so it is charged to the guests who are.",
			})
		case line.Basis == PerUnit && line.Quantity == 0:
			add(Finding{
				Code: "zero-quantity", Severity: MustResolve,
				Where:   line.DayLabel + " — " + line.Label,
				Message: fmt.Sprintf("This line has a rate of %s per %s and a quantity of nothing, so it prices at nothing and drops out of the total.", line.UnitAmount, line.Unit),
				Action:  "Enter how many " + pluralUnit(line.Unit, 2) + " the guest is being charged for.",
			})
		}
		if !line.InPackage && line.Coverage == Excluded && line.AmountMinor > 0 {
			add(Finding{
				Code: "priced-but-excluded", Severity: Advisory,
				Where:   line.DayLabel + " — " + line.Label,
				Message: fmt.Sprintf("This carries a price of %s and is marked not included, so it is shown to the guest as their own cost and is NOT in the total. That is often exactly right — a visa fee, an airport tax — but check it is what you meant.", line.Amount),
				Action:  "Leave it if the guest pays it themselves. Mark it included if your price covers it.",
			})
		}
		if strings.TrimSpace(line.DerivedFrom) == "" && line.AmountMinor > 0 {
			add(Finding{
				Code: "price-not-sourced", Severity: Advisory,
				Where:   line.DayLabel + " — " + line.Label,
				Message: "This price does not say where the figure came from. In six weeks, when the supplier has raised it, nobody will remember which quotation this was built on.",
				Action:  "Note the supplier quotation, rate card or contracted tariff, with its date.",
			})
		}
	}

	// ---- the itinerary as a sequence ----
	for _, day := range doc.Days {
		if day.PricedItems == 0 && (len(day.Included) > 0 || len(day.Excluded) > 0 || len(day.NotAddressed) > 0) {
			add(Finding{
				Code: "day-no-priced-items", Severity: Advisory,
				Where:   day.DayLabel + " — " + day.Title,
				Message: "Nothing on this day carries a price. That is normal for a free day or where the cost sits in a package line elsewhere, but it is also what a forgotten hotel looks like.",
				Action:  "Confirm the day's cost is somewhere else on the quote, or price it here.",
			})
		}
	}
	for _, gap := range dayGaps(q.Days) {
		add(gap)
	}

	// ---- the document as a whole ----
	if len(doc.Lines) == 0 {
		add(Finding{
			Code: "no-priced-lines", Severity: Advisory,
			Where:   "Price summary",
			Message: "This quote carries no priced line at all, so its total is nothing.",
			Action:  "Price at least one item before sending it.",
		})
	}
	if len(q.Terms) == 0 {
		add(Finding{
			Code: "no-terms", Severity: Advisory,
			Where:   "Terms and conditions",
			Message: "This quote has no terms. The cancellation terms, the payment schedule and what happens if a supplier raises a rate are the three things a disputed quote turns on.",
			Action:  "Add your own terms. They print at the foot of the quote.",
		})
	}
	if q.Party.ChargeablePax() == 0 {
		add(Finding{
			Code: "no-guests", Severity: Advisory,
			Where:   "Party",
			Message: "No chargeable guests are recorded, so every per-guest line prices at nothing and there is no per-guest figure.",
			Action:  "Enter how many adults and children are travelling.",
		})
	}
	if q.ValidUntil != "" {
		if until, err := time.Parse("2006-01-02", q.ValidUntil); err == nil && until.Before(now) {
			add(Finding{
				Code: "quote-expired", Severity: MustResolve,
				Where:   "Valid until " + q.ValidUntil,
				Message: "This quote's own validity date has passed. The rates behind it were held until that date and not beyond it.",
				Action:  "Re-check the supplier rates and move the validity date, or tell the guest the quote has lapsed.",
			})
		}
	}
	if !doc.Totals.Reconciled {
		add(Finding{
			Code: "reconcile-failed", Severity: Blocking,
			Where:   "Price summary",
			Message: doc.Totals.ReconcileNote,
			Action:  "Do not send this quote. This is a defect in the tool, not in your data — please report it.",
		})
	}

	sortFindings(findings)
	return findings
}

// sortFindings orders worst-first, keeping findings of equal severity in the
// order they were found, which is itinerary order.
func sortFindings(findings []Finding) {
	for i := 1; i < len(findings); i++ {
		for j := i; j > 0 && findings[j].Severity.Rank() < findings[j-1].Severity.Rank(); j-- {
			findings[j], findings[j-1] = findings[j-1], findings[j]
		}
	}
}

// dayGaps finds the days an itinerary skips and the days it covers twice.
// A quote that jumps from Day 4 to Day 6 has lost a day somewhere, and a quote
// with two blocks both headed Day 3 prints two Day 3s.
func dayGaps(days []DayBlock) []Finding {
	if len(days) < 2 {
		return nil
	}
	covered := map[int][]string{}
	low, high := days[0].FromDay, days[0].ToDay
	for _, day := range days {
		for n := day.FromDay; n <= day.ToDay; n++ {
			covered[n] = append(covered[n], day.Title)
			if n < low {
				low = n
			}
			if n > high {
				high = n
			}
		}
	}
	var findings []Finding
	for n := low; n <= high; n++ {
		switch titles := covered[n]; {
		case len(titles) == 0:
			findings = append(findings, Finding{
				Code: "day-missing", Severity: MustResolve,
				Where:   fmt.Sprintf("Day %d", n),
				Message: fmt.Sprintf("The itinerary runs from day %d to day %d but has no block for day %d. The guest reads a day that is not accounted for.", low, high, n),
				Action:  fmt.Sprintf("Add a block for day %d, or renumber the blocks around it.", n),
			})
		case len(titles) > 1:
			findings = append(findings, Finding{
				Code: "day-overlap", Severity: MustResolve,
				Where:   fmt.Sprintf("Day %d", n),
				Message: fmt.Sprintf("Two blocks both cover day %d: %s. The printed itinerary shows the same day twice.", n, strings.Join(dedupe(titles), " and ")),
				Action:  "Move one of them, or widen one block and delete the other.",
			})
		}
	}
	return findings
}

// normaliseLabel folds case and spacing so "Entrance Fees" and "entrance fees"
// are recognised as the same thing. It does nothing cleverer than that: it is
// not trying to decide that "lunch" and "midday meal" are the same item, and
// it says as much in the finding it produces.
func normaliseLabel(label string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(label))), " ")
}

func dedupe(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
