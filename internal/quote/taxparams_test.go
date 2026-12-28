package quote

import (
	"strings"
	"testing"
)

func TestShippedParametersCarryNoFigure(t *testing.T) {
	p := DefaultTaxParams()
	if p.RateBasisPoints != 0 || p.ThresholdMinor != 0 || p.FlatMinor != 0 {
		t.Fatal("this tool ships no rate, no threshold and no per-passenger amount")
	}
	if p.Confirmed {
		t.Fatal("nothing ships confirmed")
	}
	if p.EffectiveFrom != "" || p.SourceNote != "" {
		t.Fatal("a shipped figure with a shipped source would be an invented one")
	}
}

func TestConfirmationBlockers(t *testing.T) {
	cases := []struct {
		name   string
		params TaxParams
		want   []string // substrings every blocker list must contain
		clean  bool
	}{
		{
			name:   "nothing entered at all",
			params: TaxParams{Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold},
			want:   []string{"Name the circular", "date the figure took effect", "Enter the rate"},
		},
		{
			name: "rate and source but no effective date",
			params: TaxParams{Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold,
				RateBasisPoints: 500, SourceNote: "a notification"},
			want: []string{"date the figure took effect"},
		},
		{
			name: "threshold treatment set but no threshold amount",
			params: TaxParams{Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: ExcessOverThreshold,
				RateBasisPoints: 500, SourceNote: "a notification", EffectiveFrom: "2026-04-01"},
			want: []string{"Enter the threshold amount"},
		},
		{
			name: "flat mode with no amount",
			params: TaxParams{Regime: TaxTravelTax, Mode: ModeFlatPerPassenger,
				SourceNote: "an issuance", EffectiveFrom: "2026-01-01"},
			want: []string{"amount charged for each taxable passenger"},
		},
		{
			name:   "no regime and no reason",
			params: TaxParams{Regime: TaxNone, Mode: ModePercentOfBase, Treatment: NoThreshold},
			want:   []string{"Say why this quote carries no statutory tax line"},
		},
		{
			name: "no regime with a reason",
			params: TaxParams{Regime: TaxNone, Mode: ModePercentOfBase, Treatment: NoThreshold,
				NoneReason: "Domestic itinerary."},
			clean: true,
		},
		{
			name: "complete percentage parameters",
			params: TaxParams{Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: WholeBaseAboveThreshold,
				RateBasisPoints: 500, ThresholdMinor: 70_000_000, SourceNote: "a notification", EffectiveFrom: "2026-04-01"},
			clean: true,
		},
		{
			name: "complete flat parameters",
			params: TaxParams{Regime: TaxTravelTax, Mode: ModeFlatPerPassenger,
				FlatMinor: 162_000, SourceNote: "an issuance", EffectiveFrom: "2026-01-01"},
			clean: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			blockers := c.params.ConfirmationBlockers()
			if c.clean {
				if len(blockers) != 0 {
					t.Fatalf("expected no blockers, got %v", blockers)
				}
				return
			}
			joined := strings.Join(blockers, " | ")
			for _, want := range c.want {
				if !strings.Contains(joined, want) {
					t.Errorf("blockers %q do not mention %q", joined, want)
				}
			}
		})
	}
}

func TestConfirmRefusesIncompleteFigures(t *testing.T) {
	p := TaxParams{Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold, RateBasisPoints: 500}
	if err := p.Confirm("R. Operator", testNow); err == nil {
		t.Fatal("a figure with no source and no effective date must not be confirmable")
	}
	p.SourceNote, p.EffectiveFrom = "a notification the operator read", "2026-04-01"
	if err := p.Confirm("", testNow); err == nil {
		t.Fatal("an unattributed confirmation must be refused")
	}
	if err := p.Confirm("R. Operator", testNow); err != nil {
		t.Fatalf("complete figures must be confirmable: %v", err)
	}
	if !p.Confirmed || p.ConfirmedBy != "R. Operator" || p.ConfirmedOn != "2026-03-02" {
		t.Fatalf("confirmation not recorded: %+v", p)
	}
}

func TestValidateRefusesImpossibleFigures(t *testing.T) {
	base := TaxParams{Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold}
	cases := map[string]func(p *TaxParams){
		"a rate over 100 per cent": func(p *TaxParams) { p.RateBasisPoints = 10_001 },
		"a negative rate":          func(p *TaxParams) { p.RateBasisPoints = -1 },
		"a negative threshold":     func(p *TaxParams) { p.ThresholdMinor = -1 },
		"a negative flat amount":   func(p *TaxParams) { p.FlatMinor = -1 },
		"a date that is not one":   func(p *TaxParams) { p.EffectiveFrom = "1 April 2026" },
		"an unknown regime":        func(p *TaxParams) { p.Regime = "in-gst" },
		"an unknown mode":          func(p *TaxParams) { p.Mode = "per-night" },
		"an unknown treatment":     func(p *TaxParams) { p.Treatment = "slab" },
	}
	for name, mutate := range cases {
		p := base
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("the empty shipped parameters must still validate: %v", err)
	}
}

func TestSameFiguresIgnoresNotesButNotRates(t *testing.T) {
	a := TaxParams{Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold,
		RateBasisPoints: 500, SourceNote: "a notification", EffectiveFrom: "2026-04-01"}
	b := a
	b.SourceNote = "the same notification, typed properly this time"
	if !a.SameFigures(b) {
		t.Error("correcting a note is not changing a figure")
	}
	b = a
	b.RateBasisPoints = 1000
	if a.SameFigures(b) {
		t.Error("a changed rate must count as changed figures")
	}
	b = a
	pax := 2
	b.TaxablePax = &pax
	if a.SameFigures(b) {
		t.Error("a passenger-count override is a figure")
	}
	c := b
	if !b.SameFigures(c) {
		t.Error("the same override must compare equal")
	}
	b.EffectiveFrom = "2026-10-01"
	if c.SameFigures(b) {
		t.Error("a changed effective date must count as changed figures")
	}
}

func TestDescribeNeverReportsAFigureNobodyEntered(t *testing.T) {
	p := TaxParams{Regime: TaxTCS, Mode: ModePercentOfBase, Treatment: NoThreshold}
	got := p.Describe(INR)
	if !strings.Contains(got, "rate not entered") || !strings.Contains(got, "effective date not entered") {
		t.Fatalf("Describe = %q; an empty parameter set must say so", got)
	}
	p.RateBasisPoints, p.EffectiveFrom = 50, "2026-04-01"
	p.Treatment, p.ThresholdMinor = ExcessOverThreshold, 70_000_000
	got = p.Describe(INR)
	if !strings.Contains(got, "0.5% of the package price") || !strings.Contains(got, "above ₹7,00,000.00") {
		t.Fatalf("Describe = %q", got)
	}
}

func TestRegimeNamesItsInstrument(t *testing.T) {
	// The last day of the 1961 Act and the first day of the 2025 Act.
	if got := TaxTCS.Instrument("2026-03-31"); !strings.HasPrefix(got, "Section 206C(1G), Income-tax Act, 1961") {
		t.Errorf("on 31 March 2026 the India regime must name section 206C(1G) of the 1961 Act: %q", got)
	}
	if got := TaxTCS.Instrument("2026-04-01"); !strings.HasPrefix(got, "Section 394, Income-tax Act, 2025") {
		t.Errorf("from 1 April 2026 the India regime must name section 394 of the 2025 Act: %q", got)
	}
	if TaxTCS.Label("2026-03-31") != "TCS — s.206C(1G)" || TaxTCS.Label("2026-04-01") != "TCS — s.394" {
		t.Errorf("labels by date: %q / %q", TaxTCS.Label("2026-03-31"), TaxTCS.Label("2026-04-01"))
	}
	if r, err := ParseRegime("in-tcs-206c-1g"); err != nil || r != TaxTCS {
		t.Error("the stored regime value of saved quotes must still load")
	}
	if !strings.Contains(TaxTravelTax.Instrument("2026-04-01"), "Presidential Decree No. 1183") ||
		!strings.Contains(TaxTravelTax.Instrument("2026-04-01"), "TIEZA") {
		t.Error("the Philippine regime must name PD 1183 and TIEZA")
	}
	for _, raw := range []string{"tcs", "206C", "", "travel-tax"} {
		if _, err := ParseRegime(raw); err == nil {
			t.Errorf("ParseRegime(%q) must be refused rather than becoming an untaxed quote", raw)
		}
	}
}
