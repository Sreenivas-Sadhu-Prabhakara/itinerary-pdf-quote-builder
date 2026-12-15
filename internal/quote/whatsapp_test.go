package quote

import (
	"net/url"
	"strings"
	"testing"
)

func TestPreparedMessageIsNeverSent(t *testing.T) {
	doc := Build(sampleQuote(t), Operator{Name: "Backwater Journeys", Phone: "+91 98123 45678"}, testNow)
	prepared := PrepareWhatsApp(doc, testNow)

	if prepared.Status != "prepared" {
		t.Fatalf("status = %q; this tool cannot send anything, so nothing is ever anything but prepared", prepared.Status)
	}
	if !strings.HasPrefix(prepared.Link, "https://wa.me/919812345678?text=") {
		t.Fatalf("link = %q", prepared.Link)
	}
	// The link is a link the operator taps, not a request this tool makes.
	if prepared.PreparedOn == "" {
		t.Error("a prepared message is dated")
	}
}

func TestPreparedMessageCarriesTheDraftStamp(t *testing.T) {
	doc := Build(sampleQuote(t), Operator{Name: "Backwater Journeys"}, testNow)
	prepared := PrepareWhatsApp(doc, testNow)
	if !prepared.Draft {
		t.Fatal("the sample quote's tax line is unverified, so the message is a draft")
	}
	if !strings.HasPrefix(prepared.Text, "*DRAFT — tax line not verified*") {
		t.Fatalf("the draft stamp must be the first thing in the message:\n%s", prepared.Text)
	}
	if !strings.Contains(prepared.Text, "NOT VERIFIED") {
		t.Error("the price block must say the tax line is not verified")
	}
	if !strings.Contains(prepared.Text, "Total: ₹39,600.00") {
		t.Errorf("the total must be in the message:\n%s", prepared.Text)
	}
	if !strings.Contains(prepared.Text, "Days 2–4 (2026-04-02) — Alleppey houseboat") {
		t.Errorf("the itinerary must be in the message:\n%s", prepared.Text)
	}
}

func TestPreparedMessageReportsUnaddressedItems(t *testing.T) {
	q := sampleQuote(t)
	q.Days[0].Items = append(q.Days[0].Items, Item{ID: "i20", Label: "Camera fees", Basis: NoCharge})
	checked, err := q.Validate()
	if err != nil {
		t.Fatal(err)
	}
	prepared := PrepareWhatsApp(Build(checked, Operator{}, testNow), testNow)
	if !strings.Contains(prepared.Text, "Still to be confirmed*: 1 item neither included nor excluded") {
		t.Fatalf("an unaddressed item must be visible in the summary, not omitted:\n%s", prepared.Text)
	}
}

func TestLinkTextIsEncodedForWhatsApp(t *testing.T) {
	doc := Build(sampleQuote(t), Operator{Name: "Backwater Journeys"}, testNow)
	prepared := PrepareWhatsApp(doc, testNow)
	query := strings.SplitN(prepared.Link, "?text=", 2)
	if len(query) != 2 {
		t.Fatalf("no text in the link: %q", prepared.Link)
	}
	if strings.Contains(query[1], "+") {
		t.Error("a space encoded as + shows as a literal plus sign in WhatsApp")
	}
	decoded, err := url.QueryUnescape(query[1])
	if err != nil {
		t.Fatalf("the link text does not decode: %v", err)
	}
	if decoded != prepared.LinkText {
		t.Error("the link must carry exactly the text the operator was shown")
	}
}

func TestLongMessageIsShortenedForTheLinkOnly(t *testing.T) {
	q := sampleQuote(t)
	for i := 0; i < 40; i++ {
		q.Days = append(q.Days, DayBlock{
			FromDay: 10 + i, ToDay: 10 + i,
			Title: "A day with a long enough title to push this message past the length a link carries",
			ID:    "x" + string(rune('a'+i%26)),
		})
	}
	checked, err := q.Validate()
	if err != nil {
		t.Fatal(err)
	}
	prepared := PrepareWhatsApp(Build(checked, Operator{Name: "Backwater Journeys"}, testNow), testNow)
	if !prepared.Shortened {
		t.Fatalf("a %d-character message must not go in a URL whole", len(prepared.Text))
	}
	if len(prepared.LinkText) >= len(prepared.Text) {
		t.Error("the shortened form must be shorter")
	}
	if !strings.Contains(prepared.LinkText, "Total:") {
		t.Error("the short form still carries the total")
	}
	if !strings.Contains(prepared.LinkText, "DRAFT") {
		t.Error("and still carries the draft stamp")
	}
}

func TestPhoneDigits(t *testing.T) {
	cases := []struct {
		raw        string
		wantDigits string
		wantWarn   string
	}{
		{raw: "+91 98123 45678", wantDigits: "919812345678"},
		{raw: "+63 917 123 4567", wantDigits: "639171234567"},
		{raw: "(+91) 98123-45678", wantDigits: "919812345678"},
		{raw: "9812345678", wantDigits: "9812345678", wantWarn: "no country code"},
		{raw: "", wantWarn: "No phone number"},
		{raw: "12345", wantWarn: "only 5 digits"},
		{raw: "+9198123456789012345", wantWarn: "longer than any international number"},
	}
	for _, c := range cases {
		digits, warning := phoneDigits(c.raw)
		if digits != c.wantDigits {
			t.Errorf("phoneDigits(%q) = %q, want %q", c.raw, digits, c.wantDigits)
		}
		if c.wantWarn != "" && !strings.Contains(warning, c.wantWarn) {
			t.Errorf("phoneDigits(%q) warning = %q, want it to mention %q", c.raw, warning, c.wantWarn)
		}
		if c.wantWarn == "" && warning != "" {
			t.Errorf("phoneDigits(%q) warned unexpectedly: %q", c.raw, warning)
		}
	}
}

func TestNoNumberMeansNoLinkRatherThanABrokenOne(t *testing.T) {
	q := sampleQuote(t)
	q.Party.Phone = ""
	checked, err := q.Validate()
	if err != nil {
		t.Fatal(err)
	}
	prepared := PrepareWhatsApp(Build(checked, Operator{}, testNow), testNow)
	if prepared.Link != "" {
		t.Fatalf("link = %q; there is no number to link to", prepared.Link)
	}
	if !strings.Contains(prepared.Warning, "Copy the message instead") {
		t.Errorf("the operator must be told why there is no link: %q", prepared.Warning)
	}
	if prepared.Text == "" {
		t.Error("the message itself is still written")
	}
}

func TestMarkSentIsTheOperatorsOwnAssertion(t *testing.T) {
	r := New()
	q, _ := r.NewQuote("Palawan", PHP, testNow)
	if _, err := r.MarkSent(q.ID, "whatsapp", "", "", testNow); err == nil {
		t.Error("an unattributed send record must be refused")
	}
	if _, err := r.MarkSent(q.ID, "carrier pigeon", "R. Operator", "", testNow); err == nil {
		t.Error("an unknown channel must be refused")
	}
	marked, err := r.MarkSent(q.ID, "whatsapp", "R. Operator", "Tapped the link on my phone", testNow)
	if err != nil {
		t.Fatalf("MarkSent: %v", err)
	}
	if len(marked.SentMarks) != 1 {
		t.Fatalf("send marks = %d, want 1", len(marked.SentMarks))
	}
	if marked.SentMarks[0].By != "R. Operator" || marked.SentMarks[0].Channel != "whatsapp" {
		t.Fatalf("send mark = %+v", marked.SentMarks[0])
	}
	if marked.SentMarks[0].MarkedOn == "" {
		t.Error("a send mark is dated")
	}
	// Preparing a message never adds a mark.
	doc := Build(marked, Operator{}, testNow)
	prepared := PrepareWhatsApp(doc, testNow)
	saved, err := r.SavePrepared(q.ID, prepared)
	if err != nil {
		t.Fatalf("SavePrepared: %v", err)
	}
	if len(saved.SentMarks) != 1 {
		t.Fatal("preparing a message must not record a send")
	}
	if saved.Prepared == nil || saved.Prepared.Status != "prepared" {
		t.Fatal("the prepared message is kept beside the send marks, labelled as prepared")
	}
}
