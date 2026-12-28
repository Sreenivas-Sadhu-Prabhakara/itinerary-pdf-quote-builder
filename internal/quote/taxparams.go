package quote

import (
	"fmt"
	"strings"
	"time"
)

// THIS FILE IS THE ONLY PLACE IN THE TOOL WHERE A TAX RATE, A THRESHOLD OR AN
// EFFECTIVE DATE LIVES. Nothing else computes a tax figure, and no rate is
// written anywhere else — not in the interface, not in the documentation, not
// in a test fixture that could be mistaken for a default.
//
// And every one of those figures ships EMPTY.
//
// Two taxes land on a tour quote, and this tool names both by their
// instrument and asserts the amount of neither:
//
//   - INDIA — tax collected at source on an overseas tour programme package,
//     under SECTION 394 OF THE INCOME-TAX ACT, 2025 for amounts where the
//     earlier of debit or receipt is on or after 1 April 2026, and under
//     SECTION 206C(1G) OF THE INCOME-TAX ACT, 1961 before that (see
//     IncomeTaxAct2025From). The rate, the threshold and the way the threshold
//     bites have all been changed more than once by Finance Act amendment,
//     with effect from dates that moved after they were announced. A seller of
//     an overseas tour programme package collects it from the buyer; it is not
//     a tax on the operator's margin.
//
//   - PHILIPPINES — the TRAVEL TAX, imposed by PRESIDENTIAL DECREE NO. 1183
//     as amended and collected by the TOURISM INFRASTRUCTURE AND ENTERPRISE
//     ZONE AUTHORITY (TIEZA) under the TOURISM ACT OF 2009 (REPUBLIC ACT NO.
//     9593). It is a flat amount per departing passenger, it has a reduced
//     rate and a list of exemptions and reduced-rate categories, and it is
//     administered by TIEZA rather than by the BIR.
//
// A guest quoted a stale rate is the failure this file exists to prevent. So
// the operator types the figure in, says which circular or TIEZA issuance it
// came from and the date it took effect, and confirms it — and until they do,
// every quote this tool produces is stamped DRAFT and the tax line reports
// itself as NOT COMPUTED rather than as nought.
//
// The arithmetic for the tax itself — who is liable, which exemption applies,
// what the current figure is — belongs to the companion Open MSME tool
// `travel-tax-all-quoter-tcs-tieza`, which does that and only that:
//
//	https://sreenivas-sadhu-prabhakara.github.io/travel-tax-all-quoter-tcs-tieza/
//
// This builder deliberately does not reimplement it. It carries ONE parameter
// set, holds the operator's own confirmed figure, and shows the arithmetic it
// did with that figure so the guest can check the line.

// TaxRegime says which tax, if any, a quote carries.
type TaxRegime string

const (
	// TaxNone is a quote with no statutory tax line — a domestic itinerary,
	// or one where the operator has decided none applies. The decision is
	// recorded with a reason so the quote is not silently untaxed.
	TaxNone TaxRegime = "none"
	// TaxTCS is India: section 394 of the Income-tax Act, 2025, or section
	// 206C(1G) of the 1961 Act before IncomeTaxAct2025From. The stored value
	// keeps its original spelling so saved quotes still load.
	TaxTCS TaxRegime = "in-tcs-206c-1g"
	// TaxTravelTax is the Philippines, PD 1183 as amended, collected by TIEZA
	// under RA 9593.
	TaxTravelTax TaxRegime = "ph-travel-tax"
)

// IncomeTaxAct2025From is the day the Income-tax Act, 2025 replaced the 1961
// Act for TCS: it governs amounts where the earlier of debit or receipt falls
// on or after this date — section 394(1), table serial 8, "overseas tour
// programme package", counted per tax year, quarterly return Form 143. Earlier
// amounts stay under section 206C(1G) of the 1961 Act (Form 27EQ), corrections
// included. Source: https://www.taxsutra.com/lsi/act/section/147080 (text of
// section 394), checked 22 December 2026. From this date the rate on a tour
// package is 2% from the first rupee with no threshold (Finance Act 2026), 5%
// without a valid PAN — figures this tool still does not ship (the hint in
// web/index.html and the blocker in computeTax quote them as information;
// change them with this comment).
const IncomeTaxAct2025From = "2026-04-01"

// tcsUnder2025Act reports whether a YYYY-MM-DD date falls under the 2025 Act.
func tcsUnder2025Act(on string) bool { return on >= IncomeTaxAct2025From }

// Instrument is the full name of the law the regime comes from, printed on the
// quote next to the line so the guest can look it up. on is the date the quote
// is prepared, as YYYY-MM-DD; it picks the Act for India.
func (r TaxRegime) Instrument(on string) string {
	switch r {
	case TaxTCS:
		if tcsUnder2025Act(on) {
			return "Section 394, Income-tax Act, 2025 — tax collected at source on an overseas tour programme package (section 206C(1G), Income-tax Act, 1961, for amounts received or debited before 1 April 2026)"
		}
		return "Section 206C(1G), Income-tax Act, 1961 — tax collected at source on an overseas tour programme package (section 394, Income-tax Act, 2025, for amounts received or debited from 1 April 2026)"
	case TaxTravelTax:
		return "Travel tax — Presidential Decree No. 1183 as amended, collected by TIEZA under the Tourism Act of 2009 (Republic Act No. 9593)"
	case TaxNone:
		return "No statutory tax line on this quote"
	}
	return ""
}

// Label is the short name for the line on the printed quote, by the date the
// quote is prepared.
func (r TaxRegime) Label(on string) string {
	switch r {
	case TaxTCS:
		if tcsUnder2025Act(on) {
			return "TCS — s.394"
		}
		return "TCS — s.206C(1G)"
	case TaxTravelTax:
		return "Travel tax — TIEZA"
	case TaxNone:
		return "No tax line"
	}
	return string(r)
}

// ParseRegime rejects anything that is not one of the three, rather than
// falling back to "none" — an unrecognised regime arriving from a form must
// not quietly become an untaxed quote.
func ParseRegime(raw string) (TaxRegime, error) {
	switch TaxRegime(strings.TrimSpace(raw)) {
	case TaxNone:
		return TaxNone, nil
	case TaxTCS:
		return TaxTCS, nil
	case TaxTravelTax:
		return TaxTravelTax, nil
	}
	return "", fmt.Errorf("%q is not a tax regime: use none, in-tcs-206c-1g or ph-travel-tax", raw)
}

// TaxMode is the shape of the computation: a percentage of the package price,
// or a flat amount for each passenger.
type TaxMode string

const (
	// ModePercentOfBase charges a rate on the package price.
	ModePercentOfBase TaxMode = "percent-of-base"
	// ModeFlatPerPassenger charges a fixed amount for each taxable passenger.
	ModeFlatPerPassenger TaxMode = "flat-per-passenger"
)

// ParseMode rejects an unknown mode.
func ParseMode(raw string) (TaxMode, error) {
	switch TaxMode(strings.TrimSpace(raw)) {
	case ModePercentOfBase:
		return ModePercentOfBase, nil
	case ModeFlatPerPassenger:
		return ModeFlatPerPassenger, nil
	}
	return "", fmt.Errorf("%q is not a tax mode: use percent-of-base or flat-per-passenger", raw)
}

// ThresholdTreatment says what a threshold does once the package price reaches
// it. Both shapes exist in real collection provisions and they give different
// answers, so the operator picks one explicitly and the quote prints which was
// used. There is no default: an unset treatment on a confirmed percentage
// parameter is a validation error.
type ThresholdTreatment string

const (
	// NoThreshold means the rate applies from the first unit of the base.
	NoThreshold ThresholdTreatment = "none"
	// WholeBaseAboveThreshold means that once the base reaches the threshold
	// the rate applies to the WHOLE base, not only to the part above it.
	WholeBaseAboveThreshold ThresholdTreatment = "whole-base"
	// ExcessOverThreshold means the rate applies only to the part of the base
	// above the threshold.
	ExcessOverThreshold ThresholdTreatment = "excess-only"
)

// ParseThresholdTreatment rejects an unknown treatment.
func ParseThresholdTreatment(raw string) (ThresholdTreatment, error) {
	switch ThresholdTreatment(strings.TrimSpace(raw)) {
	case NoThreshold, "":
		return NoThreshold, nil
	case WholeBaseAboveThreshold:
		return WholeBaseAboveThreshold, nil
	case ExcessOverThreshold:
		return ExcessOverThreshold, nil
	}
	return "", fmt.Errorf("%q is not a threshold treatment: use none, whole-base or excess-only", raw)
}

// Explain is the sentence printed under the tax line so the guest can see what
// the threshold did.
func (t ThresholdTreatment) Explain(thresholdMinor int64, c Currency) string {
	switch t {
	case WholeBaseAboveThreshold:
		return fmt.Sprintf("The package price is at or above the %s threshold, so the rate is applied to the whole package price.", Format(thresholdMinor, c))
	case ExcessOverThreshold:
		return fmt.Sprintf("The rate is applied only to the part of the package price above the %s threshold.", Format(thresholdMinor, c))
	default:
		return "No threshold is set: the rate is applied from the first rupee or peso of the package price."
	}
}

// TaxParams is the one parameter set a quote's tax line is computed from.
//
// Every numeric field ships as nought and Confirmed ships as false. The tool
// will not treat a figure as usable until the operator has typed it, said
// where it came from, dated it, and confirmed it — see Confirm.
type TaxParams struct {
	Regime TaxRegime `json:"regime"`
	Mode   TaxMode   `json:"mode"`

	// RateBasisPoints is the rate in hundredths of one per cent: 500 is 5 per
	// cent, 50 is half a per cent. Used only in percent-of-base mode. Nought
	// means the operator has not entered a rate.
	RateBasisPoints int64 `json:"rateBasisPoints"`

	// ThresholdMinor is the package price at which the threshold bites, in
	// minor units, and Treatment says what happens then.
	ThresholdMinor int64              `json:"thresholdMinor"`
	Treatment      ThresholdTreatment `json:"treatment"`

	// FlatMinor is the amount for each taxable passenger, in minor units.
	// Used only in flat-per-passenger mode.
	FlatMinor int64 `json:"flatMinor"`

	// TaxablePax overrides the number of passengers the flat amount is
	// charged for. Nil means every chargeable guest on the quote. It is set
	// when some of the party are exempt or on a reduced rate — the operator
	// decides who, from the TIEZA list, and says so in PaxNote.
	TaxablePax *int   `json:"taxablePax"`
	PaxNote    string `json:"paxNote"`

	// EffectiveFrom is the date the operator's figure took effect, as
	// YYYY-MM-DD, from the circular or issuance itself.
	EffectiveFrom string `json:"effectiveFrom"`

	// SourceNote names that circular, notification, Finance Act amendment or
	// TIEZA issuance. It is required to confirm a figure.
	SourceNote string `json:"sourceNote"`

	// NoneReason is required when the regime is none: why this quote carries
	// no statutory tax line. "Domestic itinerary, no overseas tour programme
	// package" is an answer; silence is not.
	NoneReason string `json:"noneReason"`

	// Confirmed is the gate. False until the operator confirms the figures,
	// and every quote is DRAFT while it is false.
	Confirmed   bool   `json:"confirmed"`
	ConfirmedBy string `json:"confirmedBy"`
	ConfirmedOn string `json:"confirmedOn"`
}

// DefaultTaxParams is what ships: a parameter set with no figure in it at all.
// An empty parameter file the operator must fill is the point, not a gap.
func DefaultTaxParams() TaxParams {
	return TaxParams{
		Regime:    TaxNone,
		Mode:      ModePercentOfBase,
		Treatment: NoThreshold,
	}
}

// Validate checks the shape of the parameters. It is deliberately permissive
// about missing figures — an operator part-way through typing them in is a
// normal state — and strict about figures that are present but impossible.
func (p TaxParams) Validate() error {
	if _, err := ParseRegime(string(p.Regime)); err != nil {
		return err
	}
	if _, err := ParseMode(string(p.Mode)); err != nil {
		return err
	}
	if _, err := ParseThresholdTreatment(string(p.Treatment)); err != nil {
		return err
	}
	if p.RateBasisPoints < 0 || p.RateBasisPoints > 10_000 {
		return fmt.Errorf("a rate of %s is not a rate this tool will apply: enter it in per cent, between 0 and 100", FormatRate(p.RateBasisPoints))
	}
	if err := CheckAmount(p.ThresholdMinor); err != nil {
		return fmt.Errorf("threshold: %w", err)
	}
	if err := CheckAmount(p.FlatMinor); err != nil {
		return fmt.Errorf("per-passenger amount: %w", err)
	}
	if p.TaxablePax != nil && *p.TaxablePax < 0 {
		return fmt.Errorf("the number of taxable passengers cannot be negative")
	}
	if p.EffectiveFrom != "" {
		if _, err := time.Parse("2006-01-02", p.EffectiveFrom); err != nil {
			return fmt.Errorf("the effective date %q is not a date as YYYY-MM-DD", p.EffectiveFrom)
		}
	}
	if len(p.SourceNote) > 1000 || len(p.PaxNote) > 1000 || len(p.NoneReason) > 1000 {
		return fmt.Errorf("a note on the tax parameters is longer than this tool will store")
	}
	return nil
}

// ConfirmationBlockers lists, in the operator's words, everything still
// missing before these parameters can be confirmed. An empty slice means the
// figures are complete enough to stand behind.
//
// This is the structurally blocking part: Compute refuses to produce a tax
// amount while anything is on this list, and the document stays DRAFT.
func (p TaxParams) ConfirmationBlockers() []string {
	var blockers []string
	if p.Regime == TaxNone {
		if strings.TrimSpace(p.NoneReason) == "" {
			blockers = append(blockers, "Say why this quote carries no statutory tax line — a domestic itinerary, or a sale outside the charge. A quote with no tax line and no reason is the one that gets argued about.")
		}
		return blockers
	}
	if strings.TrimSpace(p.SourceNote) == "" {
		blockers = append(blockers, "Name the circular, notification, Finance Act amendment or TIEZA issuance the figure came from. This tool ships no rate and will not invent one.")
	}
	if strings.TrimSpace(p.EffectiveFrom) == "" {
		blockers = append(blockers, "Give the date the figure took effect. The TCS rate and threshold have both changed with effect from dates that moved after they were announced (section 206C(1G) of the 1961 Act up to 31 March 2026, section 394 of the 2025 Act from 1 April 2026).")
	}
	switch p.Mode {
	case ModePercentOfBase:
		if p.RateBasisPoints <= 0 {
			blockers = append(blockers, "Enter the rate, in per cent of the package price.")
		}
		if p.Treatment == "" {
			blockers = append(blockers, "Say what the threshold does: no threshold, the rate on the whole package price once the threshold is reached, or the rate only on the part above it.")
		}
		if p.Treatment != NoThreshold && p.ThresholdMinor <= 0 {
			blockers = append(blockers, "Enter the threshold amount, or set the treatment to “no threshold”.")
		}
	case ModeFlatPerPassenger:
		if p.FlatMinor <= 0 {
			blockers = append(blockers, "Enter the amount charged for each taxable passenger.")
		}
	}
	return blockers
}

// Confirm records the operator's confirmation, refusing it while anything is
// still missing. Confirmation is of a specific set of figures: changing any of
// them clears it again — see Register.SetTaxParams.
func (p *TaxParams) Confirm(by string, on time.Time) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if blockers := p.ConfirmationBlockers(); len(blockers) > 0 {
		return fmt.Errorf("these figures cannot be confirmed yet: %s", strings.Join(blockers, " "))
	}
	who := strings.TrimSpace(by)
	if who == "" {
		return fmt.Errorf("say who is confirming these figures — a confirmation nobody put their name to is not one")
	}
	if len(who) > 120 {
		return fmt.Errorf("that name is longer than this tool will store")
	}
	p.Confirmed = true
	p.ConfirmedBy = who
	p.ConfirmedOn = on.Format("2006-01-02")
	return nil
}

// SameFigures reports whether two parameter sets hold the same figures. The
// notes and the confirmation metadata are not figures: correcting a typo in a
// source note does not invalidate a confirmation, but changing a rate does.
func (p TaxParams) SameFigures(other TaxParams) bool {
	samePax := (p.TaxablePax == nil) == (other.TaxablePax == nil) &&
		(p.TaxablePax == nil || *p.TaxablePax == *other.TaxablePax)
	return p.Regime == other.Regime &&
		p.Mode == other.Mode &&
		p.RateBasisPoints == other.RateBasisPoints &&
		p.ThresholdMinor == other.ThresholdMinor &&
		p.Treatment == other.Treatment &&
		p.FlatMinor == other.FlatMinor &&
		p.EffectiveFrom == other.EffectiveFrom &&
		samePax
}

// Describe is the one-line summary of the figures, for the interface and for
// the printed quote. It never reports a figure the operator has not entered.
func (p TaxParams) Describe(c Currency) string {
	if p.Regime == TaxNone {
		return "No statutory tax line on this quote."
	}
	var parts []string
	switch p.Mode {
	case ModePercentOfBase:
		if p.RateBasisPoints <= 0 {
			parts = append(parts, "rate not entered")
		} else {
			parts = append(parts, FormatRate(p.RateBasisPoints)+" of the package price")
		}
		if p.Treatment != NoThreshold && p.ThresholdMinor > 0 {
			switch p.Treatment {
			case WholeBaseAboveThreshold:
				parts = append(parts, "on the whole price once it reaches "+Format(p.ThresholdMinor, c))
			case ExcessOverThreshold:
				parts = append(parts, "on the part above "+Format(p.ThresholdMinor, c))
			}
		}
	case ModeFlatPerPassenger:
		if p.FlatMinor <= 0 {
			parts = append(parts, "per-passenger amount not entered")
		} else {
			parts = append(parts, Format(p.FlatMinor, c)+" for each taxable passenger")
		}
	}
	if p.EffectiveFrom != "" {
		parts = append(parts, "effective from "+p.EffectiveFrom)
	} else {
		parts = append(parts, "effective date not entered")
	}
	return strings.Join(parts, ", ")
}
