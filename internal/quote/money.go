package quote

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Money in this tool is an int64 count of MINOR units — paise for the rupee,
// centavos for the peso — and never a binary float. A tour quote is added up,
// multiplied by a passenger count, divided back out per head and then read
// against a bank transfer, so a tenth of a paisa that drifts is a figure the
// operator cannot explain to a guest.
//
// Every amount in the data model is named "...Minor" to say so, and the
// interface prints the unit beside the figure.

// Currency is one of the two currencies this tool prices in. Both have 100
// minor units to the major unit, which is why one Minor type serves both; a
// currency with a different exponent would need more than a new constant here.
type Currency string

const (
	// INR is the Indian rupee, 100 paise.
	INR Currency = "INR"
	// PHP is the Philippine peso, 100 centavos.
	PHP Currency = "PHP"
)

// MinorPerMajor is 100 for both currencies this tool supports.
const MinorPerMajor int64 = 100

// maxMinor caps any single amount at a hundred million major units
// (₹10 crore / ₱100 million) so a mistyped figure is refused at the form
// rather than overflowing a multiplication deep in the totals.
const maxMinor int64 = 100_000_000 * 100

// ParseCurrency accepts the two currency codes, case-insensitively, and
// rejects everything else rather than defaulting — a quote in the wrong
// currency is worse than a quote that would not save.
func ParseCurrency(raw string) (Currency, error) {
	switch Currency(strings.ToUpper(strings.TrimSpace(raw))) {
	case INR:
		return INR, nil
	case PHP:
		return PHP, nil
	}
	return "", fmt.Errorf("%q is not a currency this tool prices in: use INR or PHP", raw)
}

// Symbol is what the interface and the printed quote put in front of a figure.
func (c Currency) Symbol() string {
	switch c {
	case INR:
		return "₹"
	case PHP:
		return "₱"
	}
	return ""
}

// MinorName is the name of the minor unit, printed where the model's unit has
// to be unambiguous.
func (c Currency) MinorName() string {
	switch c {
	case INR:
		return "paise"
	case PHP:
		return "centavos"
	}
	return "minor units"
}

// Format renders an amount of minor units as the operator would write it:
// Indian lakh-crore grouping for the rupee, three-digit grouping for the peso,
// always with both decimal places so a figure is never read as truncated.
func Format(minor int64, c Currency) string {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	major := minor / MinorPerMajor
	frac := minor % MinorPerMajor
	digits := strconv.FormatInt(major, 10)
	grouped := groupWestern(digits)
	if c == INR {
		grouped = groupIndian(digits)
	}
	return fmt.Sprintf("%s%s%s.%02d", sign, c.Symbol(), grouped, frac)
}

// groupWestern puts a comma every three digits from the right.
func groupWestern(digits string) string {
	var out []byte
	for i, n := 0, len(digits); i < n; i++ {
		if i > 0 && (n-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, digits[i])
	}
	return string(out)
}

// groupIndian puts a comma after the last three digits and then every two:
// 1234567 becomes 12,34,567, which is how a rupee figure is read aloud.
func groupIndian(digits string) string {
	if len(digits) <= 3 {
		return digits
	}
	head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
	var out []byte
	for i, n := 0, len(head); i < n; i++ {
		if i > 0 && (n-i)%2 == 0 {
			out = append(out, ',')
		}
		out = append(out, head[i])
	}
	return string(out) + "," + tail
}

// ParseAmountMinor reads an amount typed as major units — "12500", "12500.50",
// "12,500.5" — and returns minor units exactly. It parses the decimal by hand
// rather than through a float, because strconv.ParseFloat("1.15") is already
// not 1.15 and two multiplications later the paise are wrong.
func ParseAmountMinor(raw string) (int64, error) {
	text := strings.TrimSpace(raw)
	text = strings.ReplaceAll(text, ",", "")
	text = strings.ReplaceAll(text, "₹", "")
	text = strings.ReplaceAll(text, "₱", "")
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}
	whole, fraction, hasFraction := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	if !allDigits(whole) || (hasFraction && !allDigits(fraction)) {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if len(fraction) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places; amounts are to the paisa or centavo", raw)
	}
	for len(fraction) < 2 {
		fraction += "0"
	}
	majorPart, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is too large to be an amount", raw)
	}
	fractionPart, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if majorPart > maxMinor/MinorPerMajor {
		return 0, fmt.Errorf("%q is beyond the largest amount this tool will hold", raw)
	}
	total := majorPart*MinorPerMajor + fractionPart
	if negative {
		total = -total
	}
	return total, nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// ErrAmountRange is returned for an amount outside what this tool will hold.
var ErrAmountRange = errors.New("that amount is outside the range this tool holds")

// CheckAmount refuses an amount that is negative or beyond the cap. A quote
// line is never negative: a discount is its own line with its own label, so
// that the guest can see what was taken off and why.
func CheckAmount(minor int64) error {
	if minor < 0 {
		return fmt.Errorf("%w: an amount on a quote line cannot be negative — put a reduction on its own labelled line", ErrAmountRange)
	}
	if minor > maxMinor {
		return fmt.Errorf("%w: the largest amount is %d minor units", ErrAmountRange, maxMinor)
	}
	return nil
}

// Multiply scales an amount by a whole quantity, refusing an overflow rather
// than wrapping a total into a negative number.
func Multiply(unitMinor, quantity int64) (int64, error) {
	if quantity < 0 {
		return 0, fmt.Errorf("a quantity cannot be negative")
	}
	if quantity == 0 || unitMinor == 0 {
		return 0, nil
	}
	if unitMinor > maxMinor/quantity {
		return 0, fmt.Errorf("%w: %s times %d overflows the cap", ErrAmountRange, Format(unitMinor, INR), quantity)
	}
	return unitMinor * quantity, nil
}

// RoundingRule is the one sentence this tool states wherever a figure has been
// rounded, so the arithmetic can be checked by hand.
const RoundingRule = "Rounded to the nearest minor unit (paisa or centavo), halves away from zero. Nothing else in this tool is rounded: every other figure is an exact sum or an exact whole-number multiple."

// divRoundHalfAwayFromZero divides and rounds halves away from zero. It is the
// only rounding in the tool: a percentage of a tax base, and a grand total
// divided back out per guest. Integer arithmetic throughout, so the result is
// the same on every machine.
func divRoundHalfAwayFromZero(numerator, denominator int64) int64 {
	if denominator == 0 {
		return 0
	}
	negative := (numerator < 0) != (denominator < 0)
	n, d := numerator, denominator
	if n < 0 {
		n = -n
	}
	if d < 0 {
		d = -d
	}
	quotient := n / d
	if 2*(n%d) >= d {
		quotient++
	}
	if negative {
		return -quotient
	}
	return quotient
}

// PercentOf applies a rate given in basis points — hundredths of one per cent,
// so 500 basis points is 5 per cent — to a base in minor units, rounding by
// RoundingRule. Basis points are used rather than a decimal rate because a
// published rate like 0.5 per cent has to survive being stored and read back
// without a float anywhere near it.
func PercentOf(baseMinor, rateBasisPoints int64) int64 {
	if baseMinor == 0 || rateBasisPoints == 0 {
		return 0
	}
	return divRoundHalfAwayFromZero(baseMinor*rateBasisPoints, 10_000)
}

// FormatRate prints a basis-point rate as a percentage the way a circular
// writes it: 500 as "5%", 50 as "0.5%", 125 as "1.25%".
func FormatRate(rateBasisPoints int64) string {
	whole := rateBasisPoints / 100
	frac := rateBasisPoints % 100
	switch {
	case frac == 0:
		return fmt.Sprintf("%d%%", whole)
	case frac%10 == 0:
		return fmt.Sprintf("%d.%d%%", whole, frac/10)
	default:
		return fmt.Sprintf("%d.%02d%%", whole, frac)
	}
}
