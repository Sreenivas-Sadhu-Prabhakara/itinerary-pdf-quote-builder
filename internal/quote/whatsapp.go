package quote

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// The WhatsApp summary is PREPARED, NEVER SENT.
//
// This tool makes no outbound network call of any kind. It writes the message,
// hands the operator a wa.me link to tap on their own device, and records
// nothing as sent. Whether the guest ever received it is a fact only the
// operator knows, so "sent" exists in this tool only as something the operator
// marks by hand, dated and attributed, and the interface never shows a
// prepared message as a sent one.

// linkTextLimit is where this tool stops putting the whole summary in the
// link. A wa.me URL carries the text in the query string, and a long one is
// truncated by the browser or the app without saying so — a quote that arrives
// cut off mid-price is worse than one that arrives as a short note. Past this
// many characters the link carries a short form and the full text is there to
// copy.
const linkTextLimit = 1200

// Prepared is a message written and waiting for the operator to send it.
type Prepared struct {
	// Text is the full summary, for the operator to copy.
	Text string `json:"text"`
	// LinkText is what the wa.me link actually carries, which is the full
	// text unless it was too long for a URL.
	LinkText string `json:"linkText"`
	// Shortened is true when LinkText is not the whole summary.
	Shortened bool `json:"shortened"`
	// Link is the wa.me link the operator taps. Empty when there is no
	// usable number, and Warning says why.
	Link string `json:"link"`
	// Phone is the number the link was built for, digits only.
	Phone string `json:"phone"`
	// Warning is why there is no link, or a caution about the number.
	Warning string `json:"warning"`
	// PreparedOn is when this text was written.
	PreparedOn string `json:"preparedOn"`
	// Status is always "prepared". This tool has no other value for it: it
	// cannot send anything, so it never claims to have.
	Status string `json:"status"`
	// Draft is true when the quote it summarises is a DRAFT, in which case
	// the message itself says so in its first line.
	Draft bool `json:"draft"`
}

// SentMark is the operator's own assertion that they sent the quote. It is
// never written by the tool on its own.
type SentMark struct {
	MarkedOn string `json:"markedOn"`
	By       string `json:"by"`
	Channel  string `json:"channel"`
	Note     string `json:"note"`
}

// PrepareWhatsApp writes the summary for a built quote document.
func PrepareWhatsApp(doc Document, now time.Time) Prepared {
	out := Prepared{
		PreparedOn: now.Format("2006-01-02 15:04"),
		Status:     "prepared",
		Draft:      doc.Status == StatusDraftTaxUnverified,
	}

	var b strings.Builder
	if out.Draft {
		b.WriteString("*" + doc.Status.Stamp() + "*\n")
		b.WriteString("This is a draft: the statutory tax line on it has not been verified, so the total below does not include it.\n\n")
	}
	if name := strings.TrimSpace(doc.Operator.Name); name != "" {
		b.WriteString("*" + name + "*\n")
	}
	b.WriteString("*" + strings.TrimSpace(doc.Title) + "*\n")
	if doc.Reference != "" {
		b.WriteString("Quote " + doc.Reference + "\n")
	}
	if lead := strings.TrimSpace(doc.Party.LeadName); lead != "" {
		b.WriteString("For: " + lead + "\n")
	}
	b.WriteString(fmt.Sprintf("Party: %d %s", doc.Party.Adults, plural(doc.Party.Adults, "adult", "adults")))
	if doc.Party.Children > 0 {
		b.WriteString(fmt.Sprintf(", %d %s", doc.Party.Children, plural(doc.Party.Children, "child", "children")))
	}
	b.WriteString("\n")

	if len(doc.Days) > 0 {
		b.WriteString("\n*Itinerary*\n")
		for _, day := range doc.Days {
			b.WriteString(day.DayLabel)
			if day.Date != "" {
				b.WriteString(" (" + day.Date + ")")
			}
			b.WriteString(" — " + day.Title + "\n")
		}
	}

	included, excluded, unaddressed := countCoverage(doc)
	b.WriteString(fmt.Sprintf("\n*Included*: %d %s", included, plural(included, "item", "items")))
	b.WriteString(fmt.Sprintf("\n*Not included*: %d %s\n", excluded, plural(excluded, "item", "items")))
	if unaddressed > 0 {
		b.WriteString(fmt.Sprintf("*Still to be confirmed*: %d %s neither included nor excluded — see the quote.\n", unaddressed, plural(unaddressed, "item", "items")))
	}

	b.WriteString("\n*Price*\n")
	b.WriteString("Package: " + doc.Totals.Package + "\n")
	switch doc.Totals.Tax.State {
	case TaxComputed:
		b.WriteString(doc.Totals.Tax.Label + ": " + doc.Totals.Tax.Amount + "\n")
	case TaxNotApplicable:
		b.WriteString(doc.Totals.Tax.Label + "\n")
	default:
		b.WriteString(doc.Totals.Tax.Label + ": NOT VERIFIED — not included in the total below\n")
	}
	b.WriteString("Total: " + doc.Totals.GrandTotal + "\n")
	if doc.Totals.PerPax != "" {
		b.WriteString("Per guest: " + doc.Totals.PerPax + "\n")
	}
	if doc.ValidUntil != "" {
		b.WriteString("Valid until: " + doc.ValidUntil + "\n")
	}
	if len(doc.Terms) > 0 {
		b.WriteString("\nTerms and conditions are on the quote document.\n")
	}
	if phone := strings.TrimSpace(doc.Operator.Phone); phone != "" {
		b.WriteString("\nQuestions: " + phone + "\n")
	}
	out.Text = strings.TrimRight(b.String(), "\n")

	out.LinkText = out.Text
	if len(out.LinkText) > linkTextLimit {
		out.Shortened = true
		out.LinkText = shortSummary(doc)
	}

	digits, warning := phoneDigits(doc.Party.Phone)
	out.Phone, out.Warning = digits, warning
	if digits != "" {
		out.Link = "https://wa.me/" + digits + "?text=" + encodeForWhatsApp(out.LinkText)
	}
	return out
}

// shortSummary is the version that goes in a link when the full one is too
// long: the facts a guest needs to recognise the quote, and nothing else.
func shortSummary(doc Document) string {
	var b strings.Builder
	if doc.Status == StatusDraftTaxUnverified {
		b.WriteString("*" + doc.Status.Stamp() + "*\n")
	}
	if name := strings.TrimSpace(doc.Operator.Name); name != "" {
		b.WriteString("*" + name + "*\n")
	}
	b.WriteString("*" + strings.TrimSpace(doc.Title) + "*\n")
	if doc.Reference != "" {
		b.WriteString("Quote " + doc.Reference + "\n")
	}
	b.WriteString(fmt.Sprintf("%d %s in the itinerary.\n", len(doc.Days), plural(len(doc.Days), "block", "blocks")))
	b.WriteString("Total: " + doc.Totals.GrandTotal + "\n")
	if doc.Totals.Tax.State == TaxNotComputed {
		b.WriteString("The statutory tax line is not verified and is not in that total.\n")
	}
	b.WriteString("The full quote follows.")
	return b.String()
}

func countCoverage(doc Document) (included, excluded, unaddressed int) {
	for _, day := range doc.Days {
		included += len(day.Included)
		excluded += len(day.Excluded)
		unaddressed += len(day.NotAddressed)
	}
	return included, excluded, unaddressed
}

// encodeForWhatsApp percent-encodes the message. url.QueryEscape turns a space
// into a plus sign, which WhatsApp shows literally as a plus sign, so the
// spaces are encoded properly afterwards.
func encodeForWhatsApp(text string) string {
	return strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
}

// phoneDigits reduces a number to the digits a wa.me link needs, and says what
// is wrong with it rather than building a link to nowhere. wa.me requires the
// country code and no leading plus, zeros or spaces.
func phoneDigits(raw string) (digits, warning string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "No phone number is recorded for this party, so there is no link to tap. Copy the message instead."
	}
	var b strings.Builder
	for _, r := range trimmed {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	digits = b.String()
	if len(digits) < 10 {
		return "", fmt.Sprintf("%q has only %d digits, which is not a number with a country code in front of it. A wa.me link needs the full international number — 91 for India, 63 for the Philippines — with no plus sign and no leading zero.", trimmed, len(digits))
	}
	if len(digits) > 15 {
		return "", fmt.Sprintf("%q has %d digits, which is longer than any international number. Check it before sending.", trimmed, len(digits))
	}
	if !strings.HasPrefix(trimmed, "+") && len(digits) == 10 {
		return digits, "This number has ten digits and no country code in front of it. wa.me will read it as a number in whatever country the operator's own account is in, which may not be the guest's. Store the full international number to be sure."
	}
	return digits, ""
}

// MarkSent records the operator's own assertion that they sent the quote. The
// tool never calls this on its own: preparing a message and sending one are
// different acts and only one of them is something this tool can do.
func (r *Register) MarkSent(quoteID, channel, by, note string, now time.Time) (Quote, error) {
	at := r.index(quoteID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", quoteID)
	}
	switch strings.TrimSpace(channel) {
	case "whatsapp", "email", "printed", "other":
	default:
		return Quote{}, fmt.Errorf("%q is not a channel: use whatsapp, email, printed or other", channel)
	}
	if strings.TrimSpace(by) == "" {
		return Quote{}, fmt.Errorf("say who sent it — an unattributed record of sending is not a record")
	}
	if err := checkText("the note", note, MaxTextLen); err != nil {
		return Quote{}, err
	}
	if err := checkText("the sender", by, MaxTextLen); err != nil {
		return Quote{}, err
	}
	q := r.Quotes[at]
	q.SentMarks = append(q.SentMarks, SentMark{
		MarkedOn: now.Format("2006-01-02 15:04"),
		By:       strings.TrimSpace(by),
		Channel:  strings.TrimSpace(channel),
		Note:     strings.TrimSpace(note),
	})
	q.UpdatedOn = now.Format("2006-01-02")
	r.Quotes[at] = q
	return q, nil
}

// SavePrepared keeps the last prepared message on the quote so the operator
// can see what was written and when, next to the marks saying it was sent.
func (r *Register) SavePrepared(quoteID string, prepared Prepared) (Quote, error) {
	at := r.index(quoteID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", quoteID)
	}
	q := r.Quotes[at]
	q.Prepared = &prepared
	r.Quotes[at] = q
	return q, nil
}
