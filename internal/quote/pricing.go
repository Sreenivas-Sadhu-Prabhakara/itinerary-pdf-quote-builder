package quote

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Pricing turns the itinerary into the figures on the quote document.
//
// Two rules govern everything here.
//
// The first: EVERY PRICE LINE SAYS WHAT IT WAS DERIVED FROM. Not just the
// amount, but the unit figure, what it was multiplied by and why — "₹4,200.00
// per room-night × 6 room-nights" — plus whatever the operator noted about
// where the unit figure came from. A guest who can follow the arithmetic asks
// about the itinerary; a guest who cannot asks about the price.
//
// The second: THE TOTAL RECONCILES OR THE DOCUMENT SAYS SO. The grand total is
// the sum of the included price lines plus the tax amount, the tax base is
// stated, and the reconciliation is recomputed and checked rather than
// asserted. A total that does not add up is reported on the document itself,
// never quietly printed.

// DocumentStatus is the state of the quote as a document to send.
type DocumentStatus string

const (
	// StatusDraftTaxUnverified is the state of every quote whose tax
	// parameters the operator has not confirmed. It is not a warning badge
	// that can be dismissed: the stamp is on the printed quote and in the
	// prepared WhatsApp message, and the only way out is to confirm the
	// figures.
	StatusDraftTaxUnverified DocumentStatus = "draft-tax-unverified"
	// StatusReady is a quote whose tax line the operator has confirmed, or
	// has recorded as not applying and said why.
	StatusReady DocumentStatus = "ready"
)

// Stamp is the words printed across the quote.
func (s DocumentStatus) Stamp() string {
	if s == StatusDraftTaxUnverified {
		return "DRAFT — tax line not verified"
	}
	return ""
}

// TaxLineState says whether there is a tax figure on this quote, and if not,
// why not. "Not computed" never reads as nought: a quote with an unverified
// tax parameter reports that the line is missing, because a guest shown a
// tax-free total they will later be charged for is the failure this whole file
// is arranged around.
type TaxLineState string

const (
	// TaxComputed: the operator confirmed the figures and this is the result.
	TaxComputed TaxLineState = "computed"
	// TaxNotComputed: the figures are not confirmed, so no amount is shown
	// and the total excludes the tax.
	TaxNotComputed TaxLineState = "not-computed"
	// TaxNotApplicable: the operator recorded that no statutory tax line
	// applies to this quote, and gave a reason.
	TaxNotApplicable TaxLineState = "not-applicable"
)

// PriceLine is one priced item, with its arithmetic spelled out.
type PriceLine struct {
	DayID    string `json:"dayId"`
	DayLabel string `json:"dayLabel"`
	DayTitle string `json:"dayTitle"`
	ItemID   string `json:"itemId"`
	Label    string `json:"label"`

	Coverage  Coverage `json:"coverage"`
	Basis     Basis    `json:"basis"`
	UnitMinor int64    `json:"unitMinor"`
	Unit      string   `json:"unit"`
	Quantity  int64    `json:"quantity"`
	PaxCount  int      `json:"paxCount"`

	AmountMinor int64  `json:"amountMinor"`
	Amount      string `json:"amount"`
	UnitAmount  string `json:"unitAmount"`

	// Derivation is the arithmetic in words. Generated here, never typed.
	Derivation string `json:"derivation"`
	// DerivedFrom is the operator's note on where the unit figure came from.
	DerivedFrom string `json:"derivedFrom"`
	// InPackage is false for a priced item the quote marks as NOT included:
	// it is shown so the guest knows the cost, and it is not in the total.
	InPackage bool `json:"inPackage"`
}

// TaxLine is the statutory line on the quote.
type TaxLine struct {
	Regime     TaxRegime    `json:"regime"`
	Label      string       `json:"label"`
	Instrument string       `json:"instrument"`
	State      TaxLineState `json:"state"`

	BaseMinor int64  `json:"baseMinor"`
	Base      string `json:"base"`
	BaseNote  string `json:"baseNote"`

	TaxableMinor int64  `json:"taxableMinor"`
	AmountMinor  int64  `json:"amountMinor"`
	Amount       string `json:"amount"`

	// Derivation is the arithmetic, or the sentence saying why there is none.
	Derivation string `json:"derivation"`
	// Parameters is the operator's own figure set, printed under the line.
	Parameters string `json:"parameters"`
	// Source is the circular or issuance the operator named.
	Source string `json:"source"`
	// Confirmation is who confirmed the figures and when, or empty.
	Confirmation string `json:"confirmation"`
	// Blockers is what is still missing before the line can be computed.
	Blockers []string `json:"blockers"`
}

// Totals is the price summary at the foot of the quote.
type Totals struct {
	Currency      Currency `json:"currency"`
	MinorUnitName string   `json:"minorUnitName"`

	IncludedLineCount int    `json:"includedLineCount"`
	PackageMinor      int64  `json:"packageMinor"`
	Package           string `json:"package"`

	ExcludedPricedCount int    `json:"excludedPricedCount"`
	ExcludedPricedMinor int64  `json:"excludedPricedMinor"`
	ExcludedPriced      string `json:"excludedPriced"`

	Tax TaxLine `json:"tax"`

	GrandTotalMinor int64  `json:"grandTotalMinor"`
	GrandTotal      string `json:"grandTotal"`

	PerPaxMinor int64  `json:"perPaxMinor"`
	PerPax      string `json:"perPax"`
	PerPaxNote  string `json:"perPaxNote"`

	// Reconciled is recomputed, not asserted: the sum of the included lines
	// plus the tax amount against the grand total.
	Reconciled    bool   `json:"reconciled"`
	ReconcileNote string `json:"reconcileNote"`
	RoundingRule  string `json:"roundingRule"`
}

// ItemView is an item as the printed quote shows it, inside its day block and
// under one of the three coverage headings.
type ItemView struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Detail      string   `json:"detail"`
	Coverage    Coverage `json:"coverage"`
	Priced      bool     `json:"priced"`
	Amount      string   `json:"amount"`
	AmountMinor int64    `json:"amountMinor"`
	Derivation  string   `json:"derivation"`
	DerivedFrom string   `json:"derivedFrom"`
}

// DayView is one day block as the printed quote shows it.
type DayView struct {
	ID           string     `json:"id"`
	DayLabel     string     `json:"dayLabel"`
	Date         string     `json:"date"`
	Title        string     `json:"title"`
	Summary      string     `json:"summary"`
	Span         int        `json:"span"`
	Included     []ItemView `json:"included"`
	Excluded     []ItemView `json:"excluded"`
	NotAddressed []ItemView `json:"notAddressed"`
	SubtotalMnr  int64      `json:"subtotalMinor"`
	Subtotal     string     `json:"subtotal"`
	PricedItems  int        `json:"pricedItems"`
}

// Document is everything the printed quote and the interface need: the
// itinerary as sections, the price lines, the totals, the status stamp and the
// review findings.
type Document struct {
	QuoteID     string         `json:"quoteId"`
	Reference   string         `json:"reference"`
	Title       string         `json:"title"`
	Operator    Operator       `json:"operator"`
	Party       Party          `json:"party"`
	Currency    Currency       `json:"currency"`
	ValidUntil  string         `json:"validUntil"`
	PreparedOn  string         `json:"preparedOn"`
	Days        []DayView      `json:"days"`
	Lines       []PriceLine    `json:"lines"`
	Totals      Totals         `json:"totals"`
	Terms       []string       `json:"terms"`
	Status      DocumentStatus `json:"status"`
	Stamp       string         `json:"stamp"`
	Findings    []Finding      `json:"findings"`
	MustResolve int            `json:"mustResolve"`
	TaxToolLink string         `json:"taxToolLink"`
}

// TaxToolURL is the companion tool that owns the tax computation itself. This
// builder links to it rather than reimplementing it.
const TaxToolURL = "https://sreenivas-sadhu-prabhakara.github.io/travel-tax-all-quoter-tcs-tieza/"

// Build assembles the whole document from a quote and the operator's details.
// It is a pure function of its inputs — the same quote always produces the same
// document — which is what makes the arithmetic testable line by line.
func Build(q Quote, operator Operator, now time.Time) Document {
	doc := Document{
		QuoteID:     q.ID,
		Reference:   q.Reference,
		Title:       q.Title,
		Operator:    operator,
		Party:       q.Party,
		Currency:    q.Currency,
		ValidUntil:  q.ValidUntil,
		PreparedOn:  now.Format("2006-01-02"),
		Days:        []DayView{},
		Lines:       []PriceLine{},
		Terms:       q.Terms,
		TaxToolLink: TaxToolURL,
	}
	if doc.Terms == nil {
		doc.Terms = []string{}
	}

	var packageMinor, excludedMinor int64
	var includedCount, excludedCount int

	for _, day := range q.Days {
		view := DayView{
			ID: day.ID, DayLabel: day.DayLabel(), Date: day.Date,
			Title: day.Title, Summary: day.Summary, Span: day.Span(),
			Included: []ItemView{}, Excluded: []ItemView{}, NotAddressed: []ItemView{},
		}
		for _, item := range day.Items {
			line, priced := priceItem(day, item, q.Party, q.Currency)
			iv := ItemView{
				ID: item.ID, Label: item.Label, Detail: item.Detail,
				Coverage: item.Coverage, Priced: priced,
				DerivedFrom: item.DerivedFrom,
			}
			if priced {
				iv.Amount, iv.AmountMinor, iv.Derivation = line.Amount, line.AmountMinor, line.Derivation
				doc.Lines = append(doc.Lines, line)
				view.PricedItems++
				switch item.Coverage {
				case Included:
					packageMinor += line.AmountMinor
					includedCount++
					view.SubtotalMnr += line.AmountMinor
				case Excluded:
					excludedMinor += line.AmountMinor
					excludedCount++
				}
			}
			switch item.Coverage {
			case Included:
				view.Included = append(view.Included, iv)
			case Excluded:
				view.Excluded = append(view.Excluded, iv)
			default:
				view.NotAddressed = append(view.NotAddressed, iv)
			}
		}
		view.Subtotal = Format(view.SubtotalMnr, q.Currency)
		doc.Days = append(doc.Days, view)
	}

	// The Act is picked by the quote's own date (last changed), not the day it
	// is viewed, so a quote made before 1 April 2026 keeps the law of its date.
	taxOn := now.Format("2006-01-02")
	if _, err := time.Parse("2006-01-02", q.UpdatedOn); err == nil {
		taxOn = q.UpdatedOn
	}
	tax := computeTax(q.Tax, packageMinor, q.Party, q.Currency, includedCount, taxOn)
	grand := packageMinor + tax.AmountMinor

	totals := Totals{
		Currency:            q.Currency,
		MinorUnitName:       q.Currency.MinorName(),
		IncludedLineCount:   includedCount,
		PackageMinor:        packageMinor,
		Package:             Format(packageMinor, q.Currency),
		ExcludedPricedCount: excludedCount,
		ExcludedPricedMinor: excludedMinor,
		ExcludedPriced:      Format(excludedMinor, q.Currency),
		Tax:                 tax,
		GrandTotalMinor:     grand,
		GrandTotal:          Format(grand, q.Currency),
		RoundingRule:        RoundingRule,
	}

	// Reconciliation, recomputed from the lines rather than carried along.
	var replay int64
	for _, line := range doc.Lines {
		if line.InPackage {
			replay += line.AmountMinor
		}
	}
	totals.Reconciled = replay == packageMinor && replay+tax.AmountMinor == grand
	switch {
	case !totals.Reconciled:
		totals.ReconcileNote = fmt.Sprintf(
			"THIS TOTAL DOES NOT RECONCILE. The %d included price lines add up to %s, the tax line is %s, and the total printed is %s. Do not send this quote.",
			includedCount, Format(replay, q.Currency), tax.Amount, totals.GrandTotal)
	case tax.State == TaxNotComputed:
		totals.ReconcileNote = fmt.Sprintf(
			"%s (%d included price %s) + tax line NOT INCLUDED = %s. The tax line is not in this total, because its figures are not confirmed.",
			totals.Package, includedCount, plural(includedCount, "line", "lines"), totals.GrandTotal)
	default:
		totals.ReconcileNote = fmt.Sprintf("%s (%d included price %s) + %s (%s) = %s.",
			totals.Package, includedCount, plural(includedCount, "line", "lines"),
			tax.Amount, tax.Label, totals.GrandTotal)
	}

	if pax := q.Party.ChargeablePax(); pax > 0 {
		totals.PerPaxMinor = divRoundHalfAwayFromZero(grand, int64(pax))
		totals.PerPax = Format(totals.PerPaxMinor, q.Currency)
		totals.PerPaxNote = fmt.Sprintf("%s divided by %d chargeable %s, rounded to the nearest %s. The total above is the figure that governs; the per-guest figure is for comparison and the guests' shares need not be equal.",
			totals.GrandTotal, pax, plural(pax, "guest", "guests"), singularMinor(q.Currency))
	} else {
		totals.PerPaxNote = "No chargeable guests are on this quote, so there is no per-guest figure."
	}

	doc.Totals = totals
	doc.Status = StatusDraftTaxUnverified
	if tax.State == TaxComputed || tax.State == TaxNotApplicable {
		doc.Status = StatusReady
	}
	doc.Stamp = doc.Status.Stamp()
	doc.Findings = Review(q, doc, now)
	for _, f := range doc.Findings {
		if f.Severity == MustResolve || f.Severity == Blocking {
			doc.MustResolve++
		}
	}
	return doc
}

func plural(n int, singular, pluralWord string) string {
	if n == 1 {
		return singular
	}
	return pluralWord
}

func singularMinor(c Currency) string {
	switch c {
	case INR:
		return "paisa"
	case PHP:
		return "centavo"
	}
	return "minor unit"
}

// priceItem works out one item's amount and writes the arithmetic down. It
// returns priced=false for an item that carries no figure at all, which is a
// normal thing for an inclusion to be — "airport transfers" can be in the
// package price without a line of its own.
func priceItem(day DayBlock, item Item, party Party, c Currency) (PriceLine, bool) {
	line := PriceLine{
		DayID: day.ID, DayLabel: day.DayLabel(), DayTitle: day.Title,
		ItemID: item.ID, Label: item.Label,
		Coverage: item.Coverage, Basis: item.Basis,
		UnitMinor: item.UnitMinor, Unit: item.Unit, Quantity: item.Quantity,
		DerivedFrom: item.DerivedFrom,
		InPackage:   item.Coverage == Included,
		UnitAmount:  Format(item.UnitMinor, c),
	}
	switch item.Basis {
	case NoCharge:
		return line, false
	case PerGroup:
		line.AmountMinor = item.UnitMinor
		line.Derivation = fmt.Sprintf("%s for the whole party, charged once", Format(item.UnitMinor, c))
	case PerPax:
		count := party.Count(item.AppliesTo)
		line.PaxCount = count
		amount, err := Multiply(item.UnitMinor, int64(count))
		if err != nil {
			line.Derivation = "This line could not be priced: " + err.Error()
			line.Amount = Format(0, c)
			return line, true
		}
		line.AmountMinor = amount
		line.Derivation = fmt.Sprintf("%s per %s × %d %s",
			Format(item.UnitMinor, c), item.AppliesTo.Label(1),
			count, item.AppliesTo.Label(count))
		if count == 0 {
			line.Derivation += " — there are none of those guests on this quote, so this line prices at nothing"
		}
	case PerUnit:
		amount, err := Multiply(item.UnitMinor, item.Quantity)
		if err != nil {
			line.Derivation = "This line could not be priced: " + err.Error()
			line.Amount = Format(0, c)
			return line, true
		}
		line.AmountMinor = amount
		unit := strings.TrimSpace(item.Unit)
		line.Derivation = fmt.Sprintf("%s per %s × %s %s",
			Format(item.UnitMinor, c), unit, strconv.FormatInt(item.Quantity, 10), pluralUnit(unit, item.Quantity))
		if item.Quantity == 0 {
			line.Derivation += " — no quantity entered, so this line prices at nothing"
		}
	}
	line.Amount = Format(line.AmountMinor, c)
	return line, true
}

// pluralUnit pluralises an operator-typed unit without being clever about it:
// "room-night" becomes "room-nights", and a unit already ending in s is left
// alone.
func pluralUnit(unit string, n int64) string {
	if n == 1 || unit == "" || strings.HasSuffix(unit, "s") {
		return unit
	}
	return unit + "s"
}

// computeTax produces the statutory line. It computes an amount only from
// figures the operator has confirmed; in every other case it returns a line
// that says what is missing, with an amount of nought that the document never
// presents as "no tax to pay".
func computeTax(p TaxParams, baseMinor int64, party Party, c Currency, includedLines int, on string) TaxLine {
	line := TaxLine{
		Regime: p.Regime, Label: p.Regime.Label(on), Instrument: p.Regime.Instrument(on),
		BaseMinor: baseMinor, Base: Format(baseMinor, c),
		BaseNote: fmt.Sprintf("The tax base is the package price: the sum of the %d included price %s, %s. Items shown to the guest as not included are not in the base.",
			includedLines, plural(includedLines, "line", "lines"), Format(baseMinor, c)),
		Parameters: p.Describe(c),
		Source:     p.SourceNote,
		Blockers:   p.ConfirmationBlockers(),
		Amount:     Format(0, c),
	}
	if line.Blockers == nil {
		line.Blockers = []string{}
	}
	if p.Regime == TaxTCS {
		line.Instrument += " Cited by this quote's date, " + on + "."
		// 1961-Act figures do not govern a quote dated under the 2025 Act: back to DRAFT, figure kept.
		if _, err := time.Parse("2006-01-02", p.EffectiveFrom); err == nil && !tcsUnder2025Act(p.EffectiveFrom) && tcsUnder2025Act(on) {
			line.Blockers = append(line.Blockers, fmt.Sprintf("These TCS figures took effect on %s, under section 206C(1G) of the Income-tax Act, 1961, but this quote is dated %s, under section 394 of the Income-tax Act, 2025: on an overseas tour programme package that is 2%% of the whole package price from the first rupee, with no threshold (5%% without a valid PAN), as checked on 22 December 2026. Enter the figure in force from %s with its source and effective date, and confirm it. Your saved figures have not been changed.", p.EffectiveFrom, on, IncomeTaxAct2025From))
		}
	}
	// The confirmation is printed only where it actually governs a figure. A
	// confirmation shown beside a line that did not compute reads as an
	// assurance about nothing.
	if p.Confirmed && p.ConfirmedBy != "" && len(line.Blockers) == 0 {
		line.Confirmation = fmt.Sprintf("Confirmed by %s on %s", p.ConfirmedBy, p.ConfirmedOn)
	}

	if p.Regime == TaxNone {
		if strings.TrimSpace(p.NoneReason) == "" {
			line.State = TaxNotComputed
			line.Derivation = "No tax regime is set on this quote and no reason is recorded. Either set the regime that applies, or say why none does."
			return line
		}
		line.State = TaxNotApplicable
		line.BaseNote = ""
		line.Derivation = "No statutory tax line on this quote: " + strings.TrimSpace(p.NoneReason)
		return line
	}

	// Confirmed is necessary but not sufficient: the blockers are recomputed
	// here, so a figure or a source note deleted after a confirmation takes
	// the quote straight back to DRAFT instead of leaving a confirmed stamp
	// over an incomplete parameter set.
	if !p.Confirmed || len(line.Blockers) > 0 {
		line.State = TaxNotComputed
		line.Derivation = fmt.Sprintf(
			"NOT COMPUTED. This tool ships no %s figure and will not invent one. The rate, the threshold and the effective date are the operator's to enter and confirm, from the instrument itself or from the companion travel-tax quoter. Until then this quote is a DRAFT, no amount is shown on this line, and the absence of one is NOT a statement that nothing is payable.",
			line.Label)
		return line
	}

	line.State = TaxComputed
	switch p.Mode {
	case ModeFlatPerPassenger:
		pax := party.ChargeablePax()
		if p.TaxablePax != nil {
			pax = *p.TaxablePax
		}
		amount, err := Multiply(p.FlatMinor, int64(pax))
		if err != nil {
			line.State = TaxNotComputed
			line.Derivation = "The tax line could not be priced: " + err.Error()
			return line
		}
		line.TaxableMinor = baseMinor
		line.AmountMinor = amount
		line.Derivation = fmt.Sprintf("%s for each taxable passenger × %d %s = %s",
			Format(p.FlatMinor, c), pax, plural(pax, "passenger", "passengers"), Format(amount, c))
		if p.TaxablePax != nil {
			line.Derivation += fmt.Sprintf(" (the party is %d chargeable %s; %d counted as taxable)",
				party.ChargeablePax(), plural(party.ChargeablePax(), "guest", "guests"), pax)
		}
		if note := strings.TrimSpace(p.PaxNote); note != "" {
			line.Derivation += ". " + note
		}
		line.BaseNote = "A flat per-passenger tax does not depend on the package price. The package price is shown above for the total only."
	default:
		taxable := baseMinor
		switch p.Treatment {
		case WholeBaseAboveThreshold:
			if baseMinor < p.ThresholdMinor {
				taxable = 0
			}
		case ExcessOverThreshold:
			taxable = baseMinor - p.ThresholdMinor
			if taxable < 0 {
				taxable = 0
			}
		}
		line.TaxableMinor = taxable
		line.AmountMinor = PercentOf(taxable, p.RateBasisPoints)
		if taxable == 0 && p.Treatment != NoThreshold {
			line.Derivation = fmt.Sprintf(
				"The package price of %s is below the %s threshold the operator entered, so no %s is collected on this quote at the confirmed figures. %s",
				Format(baseMinor, c), Format(p.ThresholdMinor, c), line.Label,
				p.Treatment.Explain(p.ThresholdMinor, c))
		} else {
			line.Derivation = fmt.Sprintf("%s of %s = %s. %s",
				FormatRate(p.RateBasisPoints), Format(taxable, c), Format(line.AmountMinor, c),
				p.Treatment.Explain(p.ThresholdMinor, c))
			if p.Treatment != NoThreshold {
				line.Derivation += fmt.Sprintf(" Package price %s, taxable part %s.", Format(baseMinor, c), Format(taxable, c))
			}
		}
	}
	line.Amount = Format(line.AmountMinor, c)
	if p.EffectiveFrom != "" {
		line.Derivation += fmt.Sprintf(" Figures effective from %s.", p.EffectiveFrom)
	}
	return line
}
