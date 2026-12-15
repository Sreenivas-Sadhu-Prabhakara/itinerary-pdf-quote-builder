package quote

import (
	"strings"
	"testing"
	"time"
)

func TestParseRejectsUnknownSelections(t *testing.T) {
	// Trap: an <option> with no value submits its label. The server is the
	// place that has to refuse "— choose —" and anything else it did not
	// offer, because the form is not a trust boundary.
	for _, raw := range []string{"— choose —", "maybe", "partly"} {
		if _, err := ParseCoverage(raw); err == nil {
			t.Errorf("ParseCoverage(%q) must be refused", raw)
		}
		if _, err := ParseBasis(raw); err == nil {
			t.Errorf("ParseBasis(%q) must be refused", raw)
		}
		if _, err := ParsePaxGroup(raw); err == nil {
			t.Errorf("ParsePaxGroup(%q) must be refused", raw)
		}
	}
	// An empty value is read as the safe, visible state rather than refused:
	// an item somebody never classified is not addressed, and is reported.
	if got, err := ParseCoverage(""); err != nil || got != NotAddressed {
		t.Fatalf("ParseCoverage(\"\") = %q, %v; want not-addressed", got, err)
	}
	if got, err := ParseBasis(""); err != nil || got != NoCharge {
		t.Fatalf("ParseBasis(\"\") = %q, %v; want no-charge", got, err)
	}
	if got, err := ParsePaxGroup(""); err != nil || got != AllGuests {
		t.Fatalf("ParsePaxGroup(\"\") = %q, %v; want all-guests", got, err)
	}
}

func TestItemValidation(t *testing.T) {
	good := Item{Label: "Houseboat", Coverage: Included, Basis: PerUnit, UnitMinor: 100, Quantity: 2, Unit: "boat-night"}
	if _, err := good.Validate(); err != nil {
		t.Fatalf("a complete item must validate: %v", err)
	}
	cases := map[string]Item{
		"no label":                {Coverage: Included, Basis: NoCharge},
		"per-unit with no unit":   {Label: "Rooms", Coverage: Included, Basis: PerUnit, UnitMinor: 100, Quantity: 2},
		"a negative amount":       {Label: "Discount", Coverage: Included, Basis: PerGroup, UnitMinor: -500},
		"an absurd quantity":      {Label: "Rooms", Coverage: Included, Basis: PerUnit, UnitMinor: 100, Quantity: 10_001, Unit: "room"},
		"an unknown coverage":     {Label: "Lunch", Coverage: "sometimes", Basis: NoCharge},
		"a label longer than 500": {Label: strings.Repeat("x", 501), Coverage: Included, Basis: NoCharge},
		"a negative quantity":     {Label: "Rooms", Coverage: Included, Basis: PerUnit, UnitMinor: 100, Quantity: -1, Unit: "room"},
		"an amount past the cap":  {Label: "Charter", Coverage: Included, Basis: PerGroup, UnitMinor: maxMinor + 1},
	}
	for name, item := range cases {
		if _, err := item.Validate(); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	// A no-charge item cannot smuggle a price in.
	smuggler := Item{Label: "Breakfast", Coverage: Included, Basis: NoCharge, UnitMinor: 50_000, Quantity: 4}
	checked, err := smuggler.Validate()
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if checked.UnitMinor != 0 || checked.Quantity != 0 {
		t.Fatal("a no-charge item must carry no figure")
	}
}

func TestDayBlockValidation(t *testing.T) {
	good := DayBlock{FromDay: 2, ToDay: 4, Title: "Houseboat", Date: "2026-04-02"}
	checked, err := good.Validate()
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if checked.Span() != 3 || checked.DayLabel() != "Days 2–4" {
		t.Fatalf("span %d, label %q", checked.Span(), checked.DayLabel())
	}
	single := DayBlock{FromDay: 7, Title: "Departure"}
	checked, err = single.Validate()
	if err != nil {
		t.Fatalf("a block with no end day is a one-day block: %v", err)
	}
	if checked.ToDay != 7 || checked.DayLabel() != "Day 7" {
		t.Fatalf("got %q", checked.DayLabel())
	}
	for name, day := range map[string]DayBlock{
		"no title":         {FromDay: 1},
		"day nought":       {FromDay: 0, Title: "x"},
		"day out of range": {FromDay: 401, Title: "x"},
		"a bad date":       {FromDay: 1, Title: "x", Date: "02/04/2026"},
	} {
		if _, err := day.Validate(); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
}

func TestRegisterQuoteLifecycle(t *testing.T) {
	r := New()
	q, err := r.NewQuote("Palawan 4 nights", PHP, testNow)
	if err != nil {
		t.Fatalf("NewQuote: %v", err)
	}
	if q.ID == "" || q.Reference == "" {
		t.Fatal("a new quote needs an id and a reference")
	}
	if q.Currency != PHP {
		t.Fatalf("currency = %q", q.Currency)
	}
	if q.Tax.Confirmed {
		t.Fatal("a new quote must not start with a confirmed tax line")
	}

	// A day block, then an item in it.
	q, err = r.PutDay(q.ID, DayBlock{FromDay: 1, ToDay: 1, Title: "Arrival in Puerto Princesa"}, testNow)
	if err != nil {
		t.Fatalf("PutDay: %v", err)
	}
	if len(q.Days) != 1 || q.Days[0].ID == "" {
		t.Fatal("the day block was not added with an id")
	}
	dayID := q.Days[0].ID
	q, err = r.PutItem(q.ID, dayID, Item{Label: "Transfer", Coverage: Included, Basis: PerGroup, UnitMinor: 150_000}, testNow)
	if err != nil {
		t.Fatalf("PutItem: %v", err)
	}
	if len(q.Days[0].Items) != 1 {
		t.Fatal("the item was not added")
	}
	itemID := q.Days[0].Items[0].ID

	// Editing a day block must not wipe the items inside it.
	q, err = r.PutDay(q.ID, DayBlock{ID: dayID, FromDay: 1, ToDay: 2, Title: "Arrival and city"}, testNow)
	if err != nil {
		t.Fatalf("PutDay edit: %v", err)
	}
	if len(q.Days[0].Items) != 1 {
		t.Fatal("editing a day block must keep its items")
	}

	// Moving a block keeps its span.
	q, err = r.MoveDay(q.ID, dayID, 4, testNow)
	if err != nil {
		t.Fatalf("MoveDay: %v", err)
	}
	if q.Days[0].FromDay != 4 || q.Days[0].ToDay != 5 {
		t.Fatalf("after moving to day 4 the block is days %d-%d, want 4-5", q.Days[0].FromDay, q.Days[0].ToDay)
	}

	if _, err := r.RemoveItem(q.ID, dayID, itemID, testNow); err != nil {
		t.Fatalf("RemoveItem: %v", err)
	}
	if _, err := r.RemoveItem(q.ID, dayID, itemID, testNow); err == nil {
		t.Fatal("removing an item twice must fail loudly rather than silently succeeding")
	}
	if _, err := r.RemoveDay(q.ID, dayID, testNow); err != nil {
		t.Fatalf("RemoveDay: %v", err)
	}
	if !r.RemoveQuote(q.ID) {
		t.Fatal("RemoveQuote")
	}
	if r.RemoveQuote(q.ID) {
		t.Fatal("removing a quote twice must report that it was not there")
	}
}

func TestDayBlocksStayInItineraryOrder(t *testing.T) {
	r := New()
	q, _ := r.NewQuote("Order", INR, testNow)
	for _, day := range []DayBlock{
		{FromDay: 5, Title: "Departure"},
		{FromDay: 1, Title: "Arrival"},
		{FromDay: 2, ToDay: 4, Title: "Touring"},
	} {
		var err error
		q, err = r.PutDay(q.ID, day, testNow)
		if err != nil {
			t.Fatalf("PutDay: %v", err)
		}
	}
	var got []string
	for _, day := range q.Days {
		got = append(got, day.DayLabel())
	}
	want := []string{"Day 1", "Days 2–4", "Day 5"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("itinerary order = %v, want %v", got, want)
		}
	}
}

func TestChangingAFigureClearsTheConfirmation(t *testing.T) {
	r := New()
	q, _ := r.NewQuote("Overseas package", INR, testNow)
	params := TaxParams{
		Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold,
		RateBasisPoints: 500, SourceNote: "a notification", EffectiveFrom: "2026-04-01",
	}
	if _, err := r.SetTaxParams(q.ID, params, testNow); err != nil {
		t.Fatalf("SetTaxParams: %v", err)
	}
	q, err := r.ConfirmTax(q.ID, "R. Operator", testNow)
	if err != nil {
		t.Fatalf("ConfirmTax: %v", err)
	}
	if !q.Tax.Confirmed {
		t.Fatal("the confirmation was not recorded")
	}
	if !r.TaxDefault.Confirmed {
		t.Fatal("a confirmed parameter set becomes the default for the next quote")
	}

	// Correcting a note keeps the confirmation.
	params = q.Tax
	params.SourceNote = "the same notification, with its number"
	q, err = r.SetTaxParams(q.ID, params, testNow)
	if err != nil {
		t.Fatalf("SetTaxParams: %v", err)
	}
	if !q.Tax.Confirmed {
		t.Fatal("correcting a note must not clear a confirmation")
	}

	// Changing the rate clears it.
	params = q.Tax
	params.RateBasisPoints = 2000
	q, err = r.SetTaxParams(q.ID, params, testNow)
	if err != nil {
		t.Fatalf("SetTaxParams: %v", err)
	}
	if q.Tax.Confirmed {
		t.Fatal("changing the rate must clear the confirmation — nobody has stood behind the new figure")
	}
	doc := Build(q, Operator{}, testNow)
	if doc.Status != StatusDraftTaxUnverified {
		t.Fatal("and the quote goes back to being a draft")
	}
}

func TestNewQuoteInheritsTheConfirmedDefault(t *testing.T) {
	r := New()
	first, _ := r.NewQuote("First", INR, testNow)
	params := TaxParams{Regime: TaxTravelTax, Mode: ModeFlatPerPassenger,
		FlatMinor: 162_000, SourceNote: "an issuance", EffectiveFrom: "2026-01-01"}
	if _, err := r.SetTaxParams(first.ID, params, testNow); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ConfirmTax(first.ID, "R. Operator", testNow); err != nil {
		t.Fatal(err)
	}
	second, err := r.NewQuote("Second", PHP, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Tax.Confirmed || second.Tax.FlatMinor != 162_000 {
		t.Fatal("the operator's confirmed figures carry onto the next quote")
	}
	if second.Tax.ConfirmedOn == "" {
		t.Fatal("and the date they were confirmed travels with them, so a stale confirmation is visible")
	}
	// Three months later the same confirmation is flagged as worth rechecking.
	later := testNow.Add(120 * 24 * time.Hour)
	doc := Build(second, Operator{}, later)
	if !hasFinding(doc.Findings, "tax-confirmation-stale") {
		t.Fatal("a confirmation older than a quarter must be flagged")
	}
	if doc.Status != StatusReady {
		t.Fatal("but it is advisory: the quote is still a finished document")
	}
}

func TestNormaliseRepairsALoadedFile(t *testing.T) {
	r := &Register{Quotes: []Quote{{
		ID: "q7", Title: "Loaded", Days: []DayBlock{{
			ID: "d9", FromDay: 0, Title: "Arrival",
			Items: []Item{{ID: "i12", Label: "Lunch"}},
		}},
	}}}
	r.Normalise()
	q := r.Quotes[0]
	if q.Currency != INR {
		t.Errorf("a quote with no currency reads as rupees, got %q", q.Currency)
	}
	if q.Days[0].FromDay != 1 || q.Days[0].ToDay != 1 {
		t.Errorf("a day block with no day number becomes day 1, got %d-%d", q.Days[0].FromDay, q.Days[0].ToDay)
	}
	if q.Days[0].Items[0].Coverage != NotAddressed {
		t.Error("an item with no coverage is not addressed, never silently included")
	}
	if q.Days[0].Items[0].Basis != NoCharge {
		t.Error("an item with no basis carries no charge")
	}
	if q.Tax.Regime != TaxNone || q.Tax.Treatment != NoThreshold {
		t.Error("a quote with no tax parameters gets the empty ones")
	}
	// The counter must be ahead of every id already in the file, or the next
	// item added would collide with one that exists.
	if r.Seq < 12 {
		t.Fatalf("Seq = %d, want at least 12", r.Seq)
	}
	next, _ := r.NewQuote("Next", INR, testNow)
	if next.ID == "q7" {
		t.Fatal("a new id must not collide with one already in the file")
	}
}

func TestOperatorValidation(t *testing.T) {
	r := New()
	if err := r.SetOperator(Operator{Name: "Backwater Journeys", Accent: "#0f766e"}); err != nil {
		t.Fatalf("SetOperator: %v", err)
	}
	if err := r.SetOperator(Operator{Name: "x", Accent: "teal"}); err == nil {
		t.Error("an accent that is not a hex colour must be refused")
	}
	if err := r.SetOperator(Operator{Name: strings.Repeat("x", 501)}); err == nil {
		t.Error("an absurd name must be refused")
	}
}
