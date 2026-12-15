package quote

import "testing"

func TestParseAmountMinor(t *testing.T) {
	cases := []struct {
		raw   string
		want  int64
		wantE bool
	}{
		{raw: "", want: 0},
		{raw: "0", want: 0},
		{raw: "1", want: 100},
		{raw: "12500", want: 1_250_000},
		{raw: "12,500", want: 1_250_000},
		{raw: "12500.50", want: 1_250_050},
		{raw: "12500.5", want: 1_250_050},
		{raw: "0.01", want: 1},
		{raw: "₹1,23,456.78", want: 12_345_678},
		{raw: "₱4,999.99", want: 499_999},
		{raw: ".5", want: 50},
		{raw: "-250", want: -25_000},
		// Exactness is the point: 1.15 is 115 minor units, not 114 as a
		// float round-trip can make it.
		{raw: "1.15", want: 115},
		{raw: "2.675", wantE: true},
		{raw: "abc", wantE: true},
		{raw: "12.3.4", wantE: true},
		{raw: "1e5", wantE: true},
		{raw: "999999999999", wantE: true},
	}
	for _, c := range cases {
		got, err := ParseAmountMinor(c.raw)
		if c.wantE {
			if err == nil {
				t.Errorf("ParseAmountMinor(%q) = %d, wanted an error", c.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseAmountMinor(%q): %v", c.raw, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseAmountMinor(%q) = %d, want %d", c.raw, got, c.want)
		}
	}
}

func TestFormatGrouping(t *testing.T) {
	cases := []struct {
		minor int64
		cur   Currency
		want  string
	}{
		{0, INR, "₹0.00"},
		{1, INR, "₹0.01"},
		{100, INR, "₹1.00"},
		{1_250_000, INR, "₹12,500.00"},
		{12_345_678, INR, "₹1,23,456.78"},
		{100_000_000, INR, "₹10,00,000.00"},
		{12_345_678, PHP, "₱123,456.78"},
		{100_000_000, PHP, "₱1,000,000.00"},
		{-25_000, INR, "-₹250.00"},
	}
	for _, c := range cases {
		if got := Format(c.minor, c.cur); got != c.want {
			t.Errorf("Format(%d, %s) = %q, want %q", c.minor, c.cur, got, c.want)
		}
	}
}

func TestRoundingIsHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		num, den, want int64
	}{
		{10, 4, 3},   // 2.5 rounds to 3, not to 2
		{30, 4, 8},   // 7.5 rounds to 8
		{-10, 4, -3}, // away from zero on the negative side too
		{7, 2, 4},
		{5, 2, 3},
		{4, 2, 2},
		{1, 3, 0},
		{2, 3, 1},
		{0, 3, 0},
		{5, 0, 0}, // a zero divisor is a zero result, not a panic
	}
	for _, c := range cases {
		if got := divRoundHalfAwayFromZero(c.num, c.den); got != c.want {
			t.Errorf("divRoundHalfAwayFromZero(%d, %d) = %d, want %d", c.num, c.den, got, c.want)
		}
	}
}

func TestPercentOf(t *testing.T) {
	cases := []struct {
		base, rateBP, want int64
		note               string
	}{
		{base: 0, rateBP: 500, want: 0, note: "nothing of nothing"},
		{base: 1_000_000, rateBP: 0, want: 0, note: "a rate the operator has not entered collects nothing"},
		{base: 1_000_000, rateBP: 500, want: 50_000, note: "5% of 10,000.00 is 500.00"},
		{base: 1_000_000, rateBP: 50, want: 5_000, note: "half a per cent"},
		{base: 333_333, rateBP: 125, want: 4_167, note: "41.666... rounds up to 41.67"},
		{base: 100_050, rateBP: 50, want: 500, note: "500.25 minor units rounds to 500"},
		{base: 100_100, rateBP: 50, want: 501, note: "500.5 minor units rounds away from zero to 501"},
	}
	for _, c := range cases {
		if got := PercentOf(c.base, c.rateBP); got != c.want {
			t.Errorf("PercentOf(%d, %d) = %d, want %d (%s)", c.base, c.rateBP, got, c.want, c.note)
		}
	}
}

func TestFormatRate(t *testing.T) {
	cases := []struct {
		bp   int64
		want string
	}{
		{0, "0%"},
		{500, "5%"},
		{50, "0.5%"},
		{125, "1.25%"},
		{2000, "20%"},
		{1, "0.01%"},
	}
	for _, c := range cases {
		if got := FormatRate(c.bp); got != c.want {
			t.Errorf("FormatRate(%d) = %q, want %q", c.bp, got, c.want)
		}
	}
}

func TestMultiplyRefusesOverflow(t *testing.T) {
	if _, err := Multiply(maxMinor, 2); err == nil {
		t.Fatal("a multiplication past the cap must be refused, not wrapped")
	}
	if got, err := Multiply(1_250_000, 0); err != nil || got != 0 {
		t.Fatalf("times nought = %d, %v; want 0", got, err)
	}
	if _, err := Multiply(100, -1); err == nil {
		t.Fatal("a negative quantity must be refused")
	}
}

func TestCheckAmountRefusesNegative(t *testing.T) {
	if err := CheckAmount(-1); err == nil {
		t.Fatal("a negative amount on a quote line must be refused")
	}
	if err := CheckAmount(maxMinor + 1); err == nil {
		t.Fatal("an amount past the cap must be refused")
	}
	if err := CheckAmount(0); err != nil {
		t.Fatalf("nought is a valid amount: %v", err)
	}
}

func TestParseCurrencyRejectsUnknown(t *testing.T) {
	for _, raw := range []string{"inr", "INR", " php "} {
		if _, err := ParseCurrency(raw); err != nil {
			t.Errorf("ParseCurrency(%q): %v", raw, err)
		}
	}
	for _, raw := range []string{"", "USD", "rupees"} {
		if _, err := ParseCurrency(raw); err == nil {
			t.Errorf("ParseCurrency(%q) must be refused rather than defaulted", raw)
		}
	}
}
