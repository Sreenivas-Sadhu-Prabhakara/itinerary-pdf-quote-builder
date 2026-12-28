package quote

import (
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC)

func mustAmount(t *testing.T, raw string) int64 {
	t.Helper()
	got, err := ParseAmountMinor(raw)
	if err != nil {
		t.Fatalf("ParseAmountMinor(%q): %v", raw, err)
	}
	return got
}

// sampleQuote is a quote with the shapes the tests need: a multi-day block
// split across a seasonal rate change, per-pax and per-group items in the same
// quote, a day with nothing priced on it, and an exclusion that repeats an
// inclusion.
func sampleQuote(t *testing.T) Quote {
	t.Helper()
	q := Quote{
		ID: "q1", Reference: "Q-20260302-Q1", Title: "Kerala backwaters, 5 nights",
		Currency: INR,
		Party:    Party{LeadName: "A. Guest", Phone: "+919812345678", Adults: 2, Children: 2},
		Days: []DayBlock{
			{
				ID: "d1", FromDay: 1, ToDay: 1, Title: "Arrival in Kochi", Date: "2026-04-01",
				Items: []Item{
					{ID: "i1", Label: "Airport transfer", Coverage: Included, Basis: PerGroup,
						UnitMinor: mustAmount(t, "3500"), DerivedFrom: "Fleet rate card 2026-03-01"},
					{ID: "i2", Label: "Welcome dinner", Coverage: Included, Basis: PerPax,
						UnitMinor: mustAmount(t, "900"), AppliesTo: AllGuests, DerivedFrom: "Hotel BEO 2026-02-20"},
				},
			},
			{
				// One block, three days, and the houseboat rate changes on
				// 3 April: two priced lines, each saying which nights it is.
				ID: "d2", FromDay: 2, ToDay: 4, Title: "Alleppey houseboat", Date: "2026-04-02",
				Items: []Item{
					{ID: "i3", Label: "Houseboat, 2 Apr (low season)", Coverage: Included, Basis: PerUnit,
						UnitMinor: mustAmount(t, "9500"), Quantity: 1, Unit: "boat-night",
						DerivedFrom: "Operator tariff to 2 Apr 2026"},
					{ID: "i4", Label: "Houseboat, 3–4 Apr (season rate from 3 Apr)", Coverage: Included, Basis: PerUnit,
						UnitMinor: mustAmount(t, "11200"), Quantity: 2, Unit: "boat-night",
						DerivedFrom: "Operator tariff from 3 Apr 2026"},
					{ID: "i5", Label: "Entrance fees", Coverage: Included, Basis: PerPax,
						UnitMinor: mustAmount(t, "150"), AppliesTo: AllGuests, DerivedFrom: "Published ticket price"},
					{ID: "i6", Label: "Alcoholic drinks", Coverage: Excluded, Basis: NoCharge},
				},
			},
			{
				// A day with nothing priced on it at all.
				ID: "d3", FromDay: 5, ToDay: 5, Title: "Day at leisure in Kumarakom",
				Items: []Item{
					{ID: "i7", Label: "Breakfast at the resort", Coverage: Included, Basis: NoCharge},
				},
			},
		},
		Terms: []string{"Rates hold until the validity date on this quote."},
		Tax:   DefaultTaxParams(),
	}
	checked, err := q.Validate()
	if err != nil {
		t.Fatalf("sample quote does not validate: %v", err)
	}
	return checked
}

func TestBuildPricesEveryBasisAndShowsItsDerivation(t *testing.T) {
	doc := Build(sampleQuote(t), Operator{Name: "Backwater Journeys"}, testNow)

	want := map[string]struct {
		amount     string
		derivation string
	}{
		"i1": {"₹3,500.00", "₹3,500.00 for the whole party, charged once"},
		"i2": {"₹3,600.00", "₹900.00 per guest × 4 guests"},
		"i3": {"₹9,500.00", "₹9,500.00 per boat-night × 1 boat-night"},
		"i4": {"₹22,400.00", "₹11,200.00 per boat-night × 2 boat-nights"},
		"i5": {"₹600.00", "₹150.00 per guest × 4 guests"},
	}
	if len(doc.Lines) != len(want) {
		t.Fatalf("got %d price lines, want %d (no-charge items must not become lines)", len(doc.Lines), len(want))
	}
	for _, line := range doc.Lines {
		expect, ok := want[line.ItemID]
		if !ok {
			t.Errorf("unexpected price line for %s", line.ItemID)
			continue
		}
		if line.Amount != expect.amount {
			t.Errorf("%s amount = %s, want %s", line.ItemID, line.Amount, expect.amount)
		}
		if line.Derivation != expect.derivation {
			t.Errorf("%s derivation = %q, want %q", line.ItemID, line.Derivation, expect.derivation)
		}
	}

	// Every price line has to say where its figure came from, or the review
	// says so. Here they all do except none — check the field survives.
	for _, line := range doc.Lines {
		if line.AmountMinor > 0 && strings.TrimSpace(line.DerivedFrom) == "" {
			t.Errorf("%s carries a price with no source note", line.Label)
		}
	}
}

func TestTotalsReconcileToTheLinesPlusTax(t *testing.T) {
	q := sampleQuote(t)
	// 3,500 + 3,600 + 9,500 + 22,400 + 600 = 39,600
	doc := Build(q, Operator{}, testNow)
	if doc.Totals.Package != "₹39,600.00" {
		t.Fatalf("package price = %s, want ₹39,600.00", doc.Totals.Package)
	}
	if doc.Totals.IncludedLineCount != 5 {
		t.Fatalf("included line count = %d, want 5", doc.Totals.IncludedLineCount)
	}
	if !doc.Totals.Reconciled {
		t.Fatalf("totals must reconcile: %s", doc.Totals.ReconcileNote)
	}
	// With the tax line unconfirmed the total is the package price, and the
	// note says the tax is NOT in it.
	if doc.Totals.GrandTotalMinor != doc.Totals.PackageMinor {
		t.Fatalf("grand total %d != package %d with no tax line", doc.Totals.GrandTotalMinor, doc.Totals.PackageMinor)
	}
	if !strings.Contains(doc.Totals.ReconcileNote, "NOT INCLUDED") {
		t.Errorf("the reconciliation note must say the tax is not in the total: %q", doc.Totals.ReconcileNote)
	}
	// Per guest: 39,600 / 4 = 9,900 exactly.
	if doc.Totals.PerPax != "₹9,900.00" {
		t.Errorf("per guest = %s, want ₹9,900.00", doc.Totals.PerPax)
	}
	if !strings.Contains(doc.Totals.PerPaxNote, "rounded to the nearest paisa") {
		t.Errorf("the per-guest figure must state its rounding: %q", doc.Totals.PerPaxNote)
	}
	if doc.Totals.RoundingRule != RoundingRule {
		t.Error("the totals must carry the rounding rule")
	}
}

func TestDayWithNoPricedItemsSubtotalsToNothingAndIsFlagged(t *testing.T) {
	doc := Build(sampleQuote(t), Operator{}, testNow)
	var leisure DayView
	for _, day := range doc.Days {
		if day.ID == "d3" {
			leisure = day
		}
	}
	if leisure.ID == "" {
		t.Fatal("the day at leisure is missing from the document")
	}
	if leisure.PricedItems != 0 || leisure.SubtotalMnr != 0 {
		t.Fatalf("a day with no priced items must subtotal to nothing, got %d items / %d", leisure.PricedItems, leisure.SubtotalMnr)
	}
	if leisure.Subtotal != "₹0.00" {
		t.Errorf("subtotal = %q, want ₹0.00 printed rather than blank", leisure.Subtotal)
	}
	if len(leisure.Included) != 1 {
		t.Errorf("the unpriced inclusion must still appear under Included, got %d", len(leisure.Included))
	}
	if !hasFinding(doc.Findings, "day-no-priced-items") {
		t.Error("a day with nothing priced on it must be reported to the operator")
	}
}

func TestMultiDayBlockSpanningAPriceChange(t *testing.T) {
	doc := Build(sampleQuote(t), Operator{}, testNow)
	var boat DayView
	for _, day := range doc.Days {
		if day.ID == "d2" {
			boat = day
		}
	}
	if boat.DayLabel != "Days 2–4" {
		t.Fatalf("a three-day block heads as %q, want “Days 2–4”", boat.DayLabel)
	}
	if boat.Span != 3 {
		t.Fatalf("span = %d, want 3", boat.Span)
	}
	// 9,500 + 22,400 + 600 = 32,500 on the block, from two rates plus a
	// per-guest line, each line carrying its own derivation.
	if boat.Subtotal != "₹32,500.00" {
		t.Fatalf("block subtotal = %s, want ₹32,500.00", boat.Subtotal)
	}
	var rates []string
	for _, line := range doc.Lines {
		if line.DayID == "d2" && line.Basis == PerUnit {
			rates = append(rates, line.UnitAmount)
		}
	}
	if len(rates) != 2 || rates[0] == rates[1] {
		t.Fatalf("a block spanning a rate change needs two priced lines at different rates, got %v", rates)
	}
	for _, line := range doc.Lines {
		if line.DayID == "d2" && line.Basis == PerUnit && !strings.Contains(line.DerivedFrom, "tariff") {
			t.Errorf("each side of a rate change must name the tariff it came from: %q", line.DerivedFrom)
		}
	}
}

func TestPerPaxAndPerGroupMixedInOneQuote(t *testing.T) {
	q := sampleQuote(t)
	q.Party = Party{Adults: 3, Children: 1}
	q.Days = []DayBlock{{
		ID: "d9", FromDay: 1, ToDay: 1, Title: "Mixed basis day",
		Items: []Item{
			{ID: "i91", Label: "Coach for the day", Coverage: Included, Basis: PerGroup, UnitMinor: mustAmount(t, "6000"), DerivedFrom: "x"},
			{ID: "i92", Label: "Adult permit", Coverage: Included, Basis: PerPax, UnitMinor: mustAmount(t, "500"), AppliesTo: AdultsOnly, DerivedFrom: "x"},
			{ID: "i93", Label: "Child permit", Coverage: Included, Basis: PerPax, UnitMinor: mustAmount(t, "250"), AppliesTo: ChildrenOnly, DerivedFrom: "x"},
			{ID: "i94", Label: "Guide", Coverage: Included, Basis: PerPax, UnitMinor: mustAmount(t, "200"), AppliesTo: AllGuests, DerivedFrom: "x"},
		},
	}}
	checked, err := q.Validate()
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	doc := Build(checked, Operator{}, testNow)
	// 6,000 once + 500x3 + 250x1 + 200x4 = 6,000 + 1,500 + 250 + 800 = 8,550
	if doc.Totals.Package != "₹8,550.00" {
		t.Fatalf("package = %s, want ₹8,550.00", doc.Totals.Package)
	}
	counts := map[string]int{}
	for _, line := range doc.Lines {
		counts[line.ItemID] = line.PaxCount
	}
	if counts["i91"] != 0 || counts["i92"] != 3 || counts["i93"] != 1 || counts["i94"] != 4 {
		t.Fatalf("pax counts per line = %v; a per-group line counts no guests and each per-pax line counts its own group", counts)
	}
	for _, line := range doc.Lines {
		if line.ItemID == "i92" && line.Derivation != "₹500.00 per adult × 3 adults" {
			t.Errorf("adult line derivation = %q", line.Derivation)
		}
		if line.ItemID == "i93" && line.Derivation != "₹250.00 per child × 1 child" {
			t.Errorf("child line derivation = %q", line.Derivation)
		}
		if line.ItemID == "i91" && !strings.Contains(line.Derivation, "charged once") {
			t.Errorf("per-group line must say it is charged once: %q", line.Derivation)
		}
	}
	if !doc.Totals.Reconciled {
		t.Error("mixed-basis totals must reconcile")
	}
}

func TestPerPaxLineForAGroupWithNobodyInIt(t *testing.T) {
	q := sampleQuote(t)
	q.Party = Party{Adults: 2, Children: 0}
	q.Days = []DayBlock{{
		ID: "d9", FromDay: 1, ToDay: 1, Title: "Childless party",
		Items: []Item{
			{ID: "i95", Label: "Child entrance", Coverage: Included, Basis: PerPax,
				UnitMinor: mustAmount(t, "250"), AppliesTo: ChildrenOnly, DerivedFrom: "x"},
		},
	}}
	checked, err := q.Validate()
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	doc := Build(checked, Operator{}, testNow)
	if doc.Totals.PackageMinor != 0 {
		t.Fatalf("package = %d, want nothing", doc.Totals.PackageMinor)
	}
	if !hasFinding(doc.Findings, "per-pax-no-guests") {
		t.Fatal("a per-guest rate charged to an empty group must be reported, not silently priced at nothing")
	}
	for _, line := range doc.Lines {
		if line.ItemID == "i95" && !strings.Contains(line.Derivation, "prices at nothing") {
			t.Errorf("the line itself must say it prices at nothing: %q", line.Derivation)
		}
	}
}

func TestTaxLineUnconfirmedKeepsTheQuoteDraft(t *testing.T) {
	q := sampleQuote(t)
	q.Tax = TaxParams{
		Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold,
		RateBasisPoints: 500, SourceNote: "a circular", EffectiveFrom: "2026-04-01",
		// Confirmed deliberately left false: the figures are typed in but
		// nobody has stood behind them.
	}
	doc := Build(q, Operator{}, testNow)

	if doc.Status != StatusDraftTaxUnverified {
		t.Fatalf("status = %q, want the draft status while the tax figures are unconfirmed", doc.Status)
	}
	if doc.Stamp != "DRAFT — tax line not verified" {
		t.Fatalf("stamp = %q", doc.Stamp)
	}
	if doc.Totals.Tax.State != TaxNotComputed {
		t.Fatalf("tax state = %q, want not-computed", doc.Totals.Tax.State)
	}
	if doc.Totals.Tax.AmountMinor != 0 {
		t.Fatal("an unconfirmed tax line must compute nothing")
	}
	if !strings.Contains(doc.Totals.Tax.Derivation, "NOT COMPUTED") {
		t.Errorf("the line must say it was not computed rather than reading as nought payable: %q", doc.Totals.Tax.Derivation)
	}
	if !strings.Contains(doc.Totals.Tax.Derivation, "NOT a statement that nothing is payable") {
		t.Errorf("the line must refuse to be read as a nil liability: %q", doc.Totals.Tax.Derivation)
	}
	if !hasFinding(doc.Findings, "tax-unverified") {
		t.Error("an unconfirmed tax line must be a blocking finding")
	}
	if doc.MustResolve == 0 {
		t.Error("the blocking finding must count towards what has to be resolved")
	}

	// And once confirmed, it computes and the draft stamp goes.
	params := q.Tax
	if err := params.Confirm("R. Operator", testNow); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	q.Tax = params
	doc = Build(q, Operator{}, testNow)
	if doc.Status != StatusReady {
		t.Fatalf("status after confirmation = %q, want ready", doc.Status)
	}
	if doc.Stamp != "" {
		t.Errorf("stamp after confirmation = %q, want none", doc.Stamp)
	}
	// 5% of 39,600 = 1,980; total 41,580.
	if doc.Totals.Tax.Amount != "₹1,980.00" {
		t.Fatalf("tax = %s, want ₹1,980.00", doc.Totals.Tax.Amount)
	}
	if doc.Totals.GrandTotal != "₹41,580.00" {
		t.Fatalf("grand total = %s, want ₹41,580.00", doc.Totals.GrandTotal)
	}
	if !doc.Totals.Reconciled {
		t.Errorf("totals must reconcile with a tax line: %s", doc.Totals.ReconcileNote)
	}
	if !strings.Contains(doc.Totals.Tax.BaseNote, "package price") {
		t.Errorf("the tax base must be stated: %q", doc.Totals.Tax.BaseNote)
	}
	if !strings.Contains(doc.Totals.Tax.Confirmation, "R. Operator") {
		t.Errorf("the confirmation must name who gave it: %q", doc.Totals.Tax.Confirmation)
	}
	if !strings.Contains(doc.Totals.Tax.Instrument, "206C(1G)") {
		t.Errorf("the line must name the provision: %q", doc.Totals.Tax.Instrument)
	}
}

func TestAConfirmationOverAnIncompleteParameterSetDoesNotCompute(t *testing.T) {
	// A confirmation is of a complete set of figures. If one of them is later
	// emptied — a source note deleted, a rate cleared — the quote goes back to
	// DRAFT rather than printing a confirmed stamp over a gap.
	q := sampleQuote(t)
	q.Tax = TaxParams{
		Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold,
		RateBasisPoints: 500, EffectiveFrom: "2026-04-01",
		SourceNote: "", // emptied after the confirmation was given
		Confirmed:  true, ConfirmedBy: "R. Operator", ConfirmedOn: "2026-03-01",
	}
	doc := Build(q, Operator{}, testNow)
	if doc.Totals.Tax.State != TaxNotComputed {
		t.Fatalf("state = %q; an incomplete parameter set must not compute even when it carries a confirmation", doc.Totals.Tax.State)
	}
	if doc.Status != StatusDraftTaxUnverified {
		t.Fatal("and the quote must be a draft again")
	}
	if doc.Totals.Tax.AmountMinor != 0 || doc.Totals.GrandTotalMinor != doc.Totals.PackageMinor {
		t.Fatal("no tax amount may reach the total")
	}
	if !hasFinding(doc.Findings, "tax-unverified") {
		t.Fatal("and the operator must be told why")
	}
	if doc.Totals.Tax.Confirmation != "" {
		t.Fatalf("a confirmation must not be printed beside a line that did not compute: %q", doc.Totals.Tax.Confirmation)
	}
}

func TestThresholdTreatments(t *testing.T) {
	base := int64(1_000_000) // ₹10,000.00
	cases := []struct {
		name      string
		treatment ThresholdTreatment
		threshold int64
		rateBP    int64
		want      int64
		wantTaxed int64
	}{
		{name: "no threshold", treatment: NoThreshold, rateBP: 500, want: 50_000, wantTaxed: base},
		{name: "whole base, reached", treatment: WholeBaseAboveThreshold, threshold: 500_000, rateBP: 500, want: 50_000, wantTaxed: base},
		{name: "whole base, not reached", treatment: WholeBaseAboveThreshold, threshold: 2_000_000, rateBP: 500, want: 0, wantTaxed: 0},
		{name: "excess only", treatment: ExcessOverThreshold, threshold: 600_000, rateBP: 500, want: 20_000, wantTaxed: 400_000},
		{name: "excess only, base below threshold", treatment: ExcessOverThreshold, threshold: 2_000_000, rateBP: 500, want: 0, wantTaxed: 0},
		{name: "excess only, base equals threshold", treatment: ExcessOverThreshold, threshold: 1_000_000, rateBP: 500, want: 0, wantTaxed: 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			params := TaxParams{
				Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: c.treatment,
				ThresholdMinor: c.threshold, RateBasisPoints: c.rateBP,
				SourceNote: "operator's own note", EffectiveFrom: "2026-04-01",
				Confirmed: true, ConfirmedBy: "R. Operator", ConfirmedOn: "2026-03-01",
			}
			line := computeTax(params, base, Party{Adults: 2}, INR, 3, testNow.Format("2006-01-02"))
			if line.State != TaxComputed {
				t.Fatalf("state = %q", line.State)
			}
			if line.AmountMinor != c.want {
				t.Fatalf("tax = %d, want %d (%s)", line.AmountMinor, c.want, line.Derivation)
			}
			if line.TaxableMinor != c.wantTaxed {
				t.Fatalf("taxable part = %d, want %d", line.TaxableMinor, c.wantTaxed)
			}
			if line.BaseMinor != base {
				t.Fatalf("the base must always be stated: %d", line.BaseMinor)
			}
			if c.want == 0 && c.treatment != NoThreshold && !strings.Contains(line.Derivation, "below the") {
				t.Errorf("a below-threshold result must say so: %q", line.Derivation)
			}
		})
	}
}

func TestFlatPerPassengerTaxLine(t *testing.T) {
	taxable := 2
	params := TaxParams{
		Regime: TaxTravelTax, Mode: ModeFlatPerPassenger,
		FlatMinor: mustAmount(t, "1620"), SourceNote: "TIEZA issuance the operator checked",
		EffectiveFrom: "2026-01-01", Confirmed: true, ConfirmedBy: "R. Operator", ConfirmedOn: "2026-03-01",
	}
	line := computeTax(params, 5_000_000, Party{Adults: 3, Children: 1}, PHP, 4, testNow.Format("2006-01-02"))
	if line.Amount != "₱6,480.00" {
		t.Fatalf("flat tax = %s, want ₱6,480.00 (1,620 x 4)", line.Amount)
	}
	if !strings.Contains(line.BaseNote, "does not depend on the package price") {
		t.Errorf("a flat tax must say the package price is not its base: %q", line.BaseNote)
	}

	params.TaxablePax = &taxable
	params.PaxNote = "Two of the party are exempt under the TIEZA list; the operator confirmed which."
	line = computeTax(params, 5_000_000, Party{Adults: 3, Children: 1}, PHP, 4, testNow.Format("2006-01-02"))
	if line.Amount != "₱3,240.00" {
		t.Fatalf("with an override of 2 passengers, tax = %s, want ₱3,240.00", line.Amount)
	}
	if !strings.Contains(line.Derivation, "4 chargeable guests") || !strings.Contains(line.Derivation, "2 counted as taxable") {
		t.Errorf("the override must be visible in the derivation: %q", line.Derivation)
	}
	if !strings.Contains(line.Derivation, "exempt under the TIEZA list") {
		t.Errorf("the operator's note must print with the line: %q", line.Derivation)
	}
}

func TestNoTaxRegimeNeedsAReason(t *testing.T) {
	q := sampleQuote(t)
	q.Tax = TaxParams{Regime: TaxNone, Mode: ModePercentOfBase, Treatment: NoThreshold}
	doc := Build(q, Operator{}, testNow)
	if doc.Status != StatusDraftTaxUnverified {
		t.Fatal("a quote with no regime and no reason must stay a draft")
	}
	if doc.Totals.Tax.State != TaxNotComputed {
		t.Fatalf("state = %q, want not-computed", doc.Totals.Tax.State)
	}

	q.Tax.NoneReason = "Domestic itinerary within India; no overseas tour programme package is being sold."
	doc = Build(q, Operator{}, testNow)
	if doc.Status != StatusReady {
		t.Fatalf("status = %q; a recorded reason settles the tax line", doc.Status)
	}
	if doc.Totals.Tax.State != TaxNotApplicable {
		t.Fatalf("state = %q, want not-applicable", doc.Totals.Tax.State)
	}
	if !strings.Contains(doc.Totals.Tax.Derivation, "Domestic itinerary") {
		t.Errorf("the reason must print on the quote: %q", doc.Totals.Tax.Derivation)
	}
	if doc.Totals.GrandTotalMinor != doc.Totals.PackageMinor {
		t.Error("with no tax line the total is the package price")
	}
}

func TestExclusionThatDuplicatesAnInclusionIsFlagged(t *testing.T) {
	q := sampleQuote(t)
	q.Days = append(q.Days, DayBlock{
		ID: "d4", FromDay: 6, ToDay: 6, Title: "Departure",
		Items: []Item{
			// Spelled differently, meaning the same thing on the same quote.
			{ID: "i8", Label: "  ENTRANCE  fees ", Coverage: Excluded, Basis: NoCharge},
		},
	})
	checked, err := q.Validate()
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	doc := Build(checked, Operator{}, testNow)
	found := findingFor(doc.Findings, "include-exclude-conflict")
	if found == nil {
		t.Fatal("the same item included on one day and excluded on another must be flagged")
	}
	if found.Severity != MustResolve {
		t.Errorf("severity = %q, want must-resolve", found.Severity)
	}
	if !strings.Contains(found.Message, "Days 2–4") || !strings.Contains(found.Message, "Day 6") {
		t.Errorf("the finding must name both places: %q", found.Message)
	}
}

func TestItemThatIsNeitherIncludedNorExcluded(t *testing.T) {
	q := sampleQuote(t)
	q.Days[0].Items = append(q.Days[0].Items, Item{
		ID: "i10", Label: "Camera fees at the temple", Basis: NoCharge,
		// Coverage deliberately left blank, as a hurried operator leaves it.
	})
	checked, err := q.Validate()
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if got := checked.Days[0].Items[2].Coverage; got != NotAddressed {
		t.Fatalf("a blank coverage must become not-addressed, got %q", got)
	}
	doc := Build(checked, Operator{}, testNow)
	var seen bool
	for _, day := range doc.Days {
		for _, item := range day.NotAddressed {
			if item.ID == "i10" {
				seen = true
			}
		}
	}
	if !seen {
		t.Fatal("an unaddressed item must appear in its own section on the document, not be dropped")
	}
	finding := findingFor(doc.Findings, "item-not-addressed")
	if finding == nil || finding.Severity != MustResolve {
		t.Fatal("an unaddressed item must be a must-resolve finding")
	}
	if !strings.Contains(finding.Where, "Camera fees") {
		t.Errorf("the finding must name the item: %q", finding.Where)
	}
}

func TestPricedButExcludedIsShownAndNotCounted(t *testing.T) {
	q := sampleQuote(t)
	q.Days[0].Items = append(q.Days[0].Items, Item{
		ID: "i11", Label: "Visa fee", Coverage: Excluded, Basis: PerPax,
		UnitMinor: mustAmount(t, "2000"), AppliesTo: AllGuests, DerivedFrom: "Consulate schedule",
	})
	checked, err := q.Validate()
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	doc := Build(checked, Operator{}, testNow)
	if doc.Totals.Package != "₹39,600.00" {
		t.Fatalf("package = %s; a priced exclusion must not enter the package price", doc.Totals.Package)
	}
	if doc.Totals.ExcludedPriced != "₹8,000.00" || doc.Totals.ExcludedPricedCount != 1 {
		t.Fatalf("priced exclusions = %s over %d lines, want ₹8,000.00 over 1", doc.Totals.ExcludedPriced, doc.Totals.ExcludedPricedCount)
	}
	if !doc.Totals.Reconciled {
		t.Error("a priced exclusion must not break the reconciliation")
	}
	if !hasFinding(doc.Findings, "priced-but-excluded") {
		t.Error("a priced exclusion is worth a look before sending")
	}
}

func TestDayGapsAndOverlaps(t *testing.T) {
	q := sampleQuote(t)
	q.Days = []DayBlock{
		{ID: "d1", FromDay: 1, ToDay: 2, Title: "Arrival"},
		{ID: "d2", FromDay: 2, ToDay: 2, Title: "City tour"},
		{ID: "d3", FromDay: 5, ToDay: 5, Title: "Departure"},
	}
	checked, err := q.Validate()
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	doc := Build(checked, Operator{}, testNow)
	if !hasFinding(doc.Findings, "day-overlap") {
		t.Error("two blocks covering day 2 must be flagged")
	}
	missing := 0
	for _, f := range doc.Findings {
		if f.Code == "day-missing" {
			missing++
		}
	}
	if missing != 2 {
		t.Errorf("days 3 and 4 are not covered: got %d day-missing findings, want 2", missing)
	}
}

func TestFindingsAreOrderedWorstFirst(t *testing.T) {
	doc := Build(sampleQuote(t), Operator{}, testNow)
	if len(doc.Findings) == 0 {
		t.Fatal("the sample quote has an unverified tax line, so it has findings")
	}
	if doc.Findings[0].Severity != Blocking {
		t.Fatalf("first finding = %q, want the blocking one first", doc.Findings[0].Severity)
	}
	last := -1
	for _, f := range doc.Findings {
		if f.Severity.Rank() < last {
			t.Fatalf("findings are out of order at %q", f.Code)
		}
		last = f.Severity.Rank()
	}
}

func hasFinding(findings []Finding, code string) bool { return findingFor(findings, code) != nil }

func findingFor(findings []Finding, code string) *Finding {
	for i := range findings {
		if findings[i].Code == code {
			return &findings[i]
		}
	}
	return nil
}

func TestTCSLineCitesTheActInForceOnThePreparedDate(t *testing.T) {
	q := sampleQuote(t)
	params := TaxParams{
		Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold,
		RateBasisPoints: 200, SourceNote: "s.394 as amended by the Finance Act 2026", EffectiveFrom: "2026-04-01",
	}
	if err := params.Confirm("R. Operator", testNow); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	q.Tax = params
	before := Build(q, Operator{}, time.Date(2026, time.March, 31, 23, 0, 0, 0, time.UTC))
	after := Build(q, Operator{}, time.Date(2026, time.April, 1, 9, 0, 0, 0, time.UTC))
	if before.Totals.Tax.Label != "TCS — s.206C(1G)" || !strings.HasPrefix(before.Totals.Tax.Instrument, "Section 206C(1G)") {
		t.Errorf("31 March 2026: %q / %q", before.Totals.Tax.Label, before.Totals.Tax.Instrument)
	}
	if after.Totals.Tax.Label != "TCS — s.394" || !strings.HasPrefix(after.Totals.Tax.Instrument, "Section 394, Income-tax Act, 2025") {
		t.Errorf("1 April 2026: %q / %q", after.Totals.Tax.Label, after.Totals.Tax.Instrument)
	}
	// 2% of 39,600 = 792, from the first rupee; the date changes the citation, never the amount.
	if after.Totals.Tax.Amount != "₹792.00" || before.Totals.Tax.AmountMinor != after.Totals.Tax.AmountMinor {
		t.Errorf("tax = %s / %s, want ₹792.00 both", before.Totals.Tax.Amount, after.Totals.Tax.Amount)
	}
	if !strings.Contains(after.Totals.ReconcileNote, "TCS — s.394") {
		t.Errorf("the reconcile line must carry the current label: %q", after.Totals.ReconcileNote)
	}
	if after.Status != StatusReady || hasFinding(after.Findings, "tax-unverified") {
		t.Error("figures effective from 1 April 2026 are not old figures")
	}
}

func TestTCSFiguresFromBeforeThe2025ActDoNotMakeAQuoteReady(t *testing.T) {
	q := sampleQuote(t)
	params := TaxParams{
		Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold,
		RateBasisPoints: 500, SourceNote: "Finance Act 2025", EffectiveFrom: "2026-03-31",
	}
	if err := params.Confirm("R. Operator", testNow); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	q.Tax = params
	onOldDay := Build(q, Operator{}, time.Date(2026, time.March, 31, 9, 0, 0, 0, time.UTC))
	onNewDay := Build(q, Operator{}, time.Date(2026, time.April, 1, 9, 0, 0, 0, time.UTC))
	// 31 March 2026: still the 1961 Act, 5% of 39,600 = 1,980, ready.
	if onOldDay.Status != StatusReady || onOldDay.Totals.Tax.Amount != "₹1,980.00" || onOldDay.Totals.Tax.Label != "TCS — s.206C(1G)" {
		t.Errorf("31 March: status %q, tax %s, label %q", onOldDay.Status, onOldDay.Totals.Tax.Amount, onOldDay.Totals.Tax.Label)
	}
	// review: from 1 April 2026 a 5% figure printed as "TCS — s.394" and "Ready to send" was wrong (s.394 gives 2%).
	if onNewDay.Status != StatusDraftTaxUnverified || onNewDay.Totals.Tax.State != TaxNotComputed {
		t.Fatalf("1 April: status %q, state %q: 1961-Act figures must not make a 2025-Act quote ready", onNewDay.Status, onNewDay.Totals.Tax.State)
	}
	f := findingFor(onNewDay.Findings, "tax-unverified")
	if f == nil || f.Severity != Blocking || !strings.Contains(f.Message, "took effect on 2026-03-31") || !strings.Contains(f.Message, "section 394") || !strings.Contains(f.Message, "2% of the whole package price") {
		t.Fatalf("the blocking finding must say why: %+v", f)
	}
	if onNewDay.Totals.Tax.Confirmation != "" {
		t.Error("a confirmation must not print beside a line that did not compute")
	}
	// The saved figures themselves are untouched.
	if q.Tax.RateBasisPoints != 500 || !q.Tax.Confirmed {
		t.Error("the saved figures must not change")
	}
}

func TestQuoteKeepsTheActOfItsOwnDate(t *testing.T) {
	q := sampleQuote(t)
	params := TaxParams{
		Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold,
		RateBasisPoints: 500, SourceNote: "Finance Act 2025", EffectiveFrom: "2025-04-01",
	}
	if err := params.Confirm("R. Operator", time.Date(2026, time.March, 20, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	q.Tax = params
	q.UpdatedOn = "2026-03-20"
	december := time.Date(2026, time.December, 29, 9, 0, 0, 0, time.UTC)
	// review: a quote last changed on 20 March 2026, reopened in December, keeps the 1961 Act and its figure.
	old := Build(q, Operator{}, december)
	if old.Status != StatusReady || old.Totals.Tax.Label != "TCS — s.206C(1G)" || old.Totals.Tax.Amount != "₹1,980.00" {
		t.Errorf("old quote: status %q, label %q, tax %s", old.Status, old.Totals.Tax.Label, old.Totals.Tax.Amount)
	}
	if !strings.HasSuffix(old.Totals.Tax.Instrument, "Cited by this quote's date, 2026-03-20.") {
		t.Errorf("the line must say which date picked the Act: %q", old.Totals.Tax.Instrument)
	}
	// The same quote changed in December is dated under the 2025 Act, so its 1961-Act figures block it.
	q.UpdatedOn = "2026-12-29"
	now := Build(q, Operator{}, december)
	if now.Status != StatusDraftTaxUnverified || now.Totals.Tax.Label != "TCS — s.394" {
		t.Errorf("changed quote: status %q, label %q", now.Status, now.Totals.Tax.Label)
	}
	// No UpdatedOn (a hand-made record): the day it is viewed.
	q.UpdatedOn = ""
	if Build(q, Operator{}, december).Totals.Tax.Label != "TCS — s.394" {
		t.Error("without a quote date the view date picks the Act")
	}
}
