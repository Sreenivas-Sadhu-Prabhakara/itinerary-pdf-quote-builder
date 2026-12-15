package quote

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The itinerary model. A tour quote is a sequence of day blocks, each holding
// items, and every item declares one of three things about itself: it is
// included in the price, it is excluded from the price, or NOBODY HAS SAID.
//
// The third state is the one this tool exists to make visible. An item that is
// neither included nor excluded is exactly the gap a guest argues about on the
// third evening — "I assumed the entrance fees were in it" — so it is modelled
// as its own state, carried through to the printed quote, and reported before
// the operator sends anything.

// Coverage is what a quote says about an item.
type Coverage string

const (
	// Included: the price covers it.
	Included Coverage = "included"
	// Excluded: the price does not cover it and the quote says so.
	Excluded Coverage = "excluded"
	// NotAddressed: the quote says nothing about it. Never silently dropped.
	NotAddressed Coverage = "not-addressed"
)

// ParseCoverage rejects an unknown coverage rather than guessing. An empty
// string is read as not-addressed, which is the honest reading of an item
// somebody added and never classified, and is reported loudly.
func ParseCoverage(raw string) (Coverage, error) {
	switch Coverage(strings.TrimSpace(raw)) {
	case Included:
		return Included, nil
	case Excluded:
		return Excluded, nil
	case NotAddressed, "":
		return NotAddressed, nil
	}
	return "", fmt.Errorf("%q is not a coverage: use included, excluded or not-addressed", raw)
}

// Label is how the coverage reads on the printed quote.
func (c Coverage) Label() string {
	switch c {
	case Included:
		return "Included"
	case Excluded:
		return "Not included"
	case NotAddressed:
		return "Not addressed"
	}
	return string(c)
}

// Basis is how an item's price is worked out from its unit figure.
type Basis string

const (
	// PerPax multiplies by a count of guests.
	PerPax Basis = "per-pax"
	// PerGroup charges the figure once for the whole party.
	PerGroup Basis = "per-group"
	// PerUnit multiplies by a quantity of something the operator names —
	// room-nights, vehicle-days, permits.
	PerUnit Basis = "per-unit"
	// NoCharge is an item with no price of its own: it is in the package, or
	// it is the guest's own cost, and the quote carries no figure for it.
	NoCharge Basis = "no-charge"
)

// ParseBasis rejects an unknown basis. An empty basis is read as no-charge,
// which prices nothing and so cannot inflate a total by accident.
func ParseBasis(raw string) (Basis, error) {
	switch Basis(strings.TrimSpace(raw)) {
	case PerPax:
		return PerPax, nil
	case PerGroup:
		return PerGroup, nil
	case PerUnit:
		return PerUnit, nil
	case NoCharge, "":
		return NoCharge, nil
	}
	return "", fmt.Errorf("%q is not a pricing basis: use per-pax, per-group, per-unit or no-charge", raw)
}

// PaxGroup is which guests a per-pax item is charged for.
type PaxGroup string

const (
	// AllGuests is every chargeable guest: adults and children.
	AllGuests PaxGroup = "all-guests"
	// AdultsOnly is the adults.
	AdultsOnly PaxGroup = "adults"
	// ChildrenOnly is the children.
	ChildrenOnly PaxGroup = "children"
)

// ParsePaxGroup rejects an unknown group; empty means all chargeable guests.
func ParsePaxGroup(raw string) (PaxGroup, error) {
	switch PaxGroup(strings.TrimSpace(raw)) {
	case AllGuests, "":
		return AllGuests, nil
	case AdultsOnly:
		return AdultsOnly, nil
	case ChildrenOnly:
		return ChildrenOnly, nil
	}
	return "", fmt.Errorf("%q is not a guest group: use all-guests, adults or children", raw)
}

// Label is how the group reads in a price line's derivation.
func (g PaxGroup) Label(count int) string {
	noun := func(singular, plural string) string {
		if count == 1 {
			return singular
		}
		return plural
	}
	switch g {
	case AdultsOnly:
		return noun("adult", "adults")
	case ChildrenOnly:
		return noun("child", "children")
	default:
		return noun("guest", "guests")
	}
}

// Size caps. A tour quote is a few days of a few items; the caps exist so a
// broken import cannot fill the disk or hang the print view.
const (
	MaxTextLen      = 500
	MaxLongTextLen  = 2000
	MaxItemsPerDay  = 60
	MaxDayBlocks    = 90
	MaxTermsLines   = 60
	MaxQuotes       = 400
	MaxPax          = 400
	MaxQuantity     = 10_000
	MaxItineraryDay = 400
)

// Item is one line of a day block.
type Item struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Detail   string   `json:"detail"`
	Coverage Coverage `json:"coverage"`

	Basis     Basis    `json:"basis"`
	UnitMinor int64    `json:"unitMinor"`
	Quantity  int64    `json:"quantity"`
	Unit      string   `json:"unit"`
	AppliesTo PaxGroup `json:"appliesTo"`

	// DerivedFrom is where the figure came from in the operator's own words:
	// a supplier quotation, a rate card, a contracted tariff with its date.
	// It is printed under the price line, because a price a guest cannot
	// trace is a price they negotiate.
	DerivedFrom string `json:"derivedFrom"`
}

// DayBlock is one block of the itinerary. It can span several days — "Days
// 3–5, Palawan" — which is how operators actually write them, and why the
// block carries a range rather than a single day number.
type DayBlock struct {
	ID      string `json:"id"`
	FromDay int    `json:"fromDay"`
	ToDay   int    `json:"toDay"`
	Date    string `json:"date"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Items   []Item `json:"items"`
}

// Span is how many days the block covers.
func (d DayBlock) Span() int {
	if d.ToDay < d.FromDay {
		return 1
	}
	return d.ToDay - d.FromDay + 1
}

// DayLabel reads the way the printed itinerary heads the block.
func (d DayBlock) DayLabel() string {
	if d.Span() <= 1 {
		return "Day " + strconv.Itoa(d.FromDay)
	}
	return fmt.Sprintf("Days %d–%d", d.FromDay, d.ToDay)
}

// Party is who is travelling. Infants are deliberately not a field: every
// supplier counts them differently, so an infant travelling free is a line in
// the party note, and an infant who is charged is a priced item.
type Party struct {
	LeadName string `json:"leadName"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Adults   int    `json:"adults"`
	Children int    `json:"children"`
	Note     string `json:"note"`
}

// ChargeablePax is adults plus children: the count a per-pax item charged to
// all guests multiplies by.
func (p Party) ChargeablePax() int { return p.Adults + p.Children }

// Count is the number of guests in one group.
func (p Party) Count(g PaxGroup) int {
	switch g {
	case AdultsOnly:
		return p.Adults
	case ChildrenOnly:
		return p.Children
	default:
		return p.ChargeablePax()
	}
}

// Operator is the branding on the quote: the agency's own details, typed once
// and carried onto every quote it prints.
type Operator struct {
	Name     string `json:"name"`
	Tagline  string `json:"tagline"`
	Phone    string `json:"phone"`
	Email    string `json:"email"`
	Website  string `json:"website"`
	Address  string `json:"address"`
	Registry string `json:"registry"`
	Accent   string `json:"accent"`
}

// Quote is one priced itinerary for one party.
type Quote struct {
	ID         string     `json:"id"`
	Reference  string     `json:"reference"`
	Title      string     `json:"title"`
	Currency   Currency   `json:"currency"`
	Party      Party      `json:"party"`
	Days       []DayBlock `json:"days"`
	Terms      []string   `json:"terms"`
	Tax        TaxParams  `json:"tax"`
	ValidUntil string     `json:"validUntil"`
	CreatedOn  string     `json:"createdOn"`
	UpdatedOn  string     `json:"updatedOn"`
	Prepared   *Prepared  `json:"prepared"`
	SentMarks  []SentMark `json:"sentMarks"`
}

// Register is everything the tool stores: the operator's own details, the
// parameter set they have confirmed, and their quotes.
type Register struct {
	Operator   Operator  `json:"operator"`
	TaxDefault TaxParams `json:"taxDefault"`
	Quotes     []Quote   `json:"quotes"`
	Seq        int64     `json:"seq"`
}

// New starts an empty register with no tax figure in it.
func New() *Register {
	return &Register{TaxDefault: DefaultTaxParams(), Quotes: []Quote{}}
}

// nextID hands out the ids for quotes, day blocks and items from one counter,
// so an id is unique across the whole register and stays stable once given.
func (r *Register) nextID(prefix string) string {
	r.Seq++
	return prefix + strconv.FormatInt(r.Seq, 10)
}

// Normalise repairs a register loaded from disk: it fills in ids, reads a
// missing coverage as not-addressed rather than dropping the item, sorts day
// blocks into itinerary order, and makes sure the counter is ahead of every id
// already in use.
func (r *Register) Normalise() {
	if r.Quotes == nil {
		r.Quotes = []Quote{}
	}
	if r.TaxDefault.Mode == "" {
		r.TaxDefault.Mode = ModePercentOfBase
	}
	if r.TaxDefault.Regime == "" {
		r.TaxDefault.Regime = TaxNone
	}
	if r.TaxDefault.Treatment == "" {
		r.TaxDefault.Treatment = NoThreshold
	}
	highest := r.Seq
	note := func(id string) {
		for _, prefix := range []string{"q", "d", "i"} {
			if n, err := strconv.ParseInt(strings.TrimPrefix(id, prefix), 10, 64); err == nil && strings.HasPrefix(id, prefix) && n > highest {
				highest = n
			}
		}
	}
	for qi := range r.Quotes {
		q := &r.Quotes[qi]
		note(q.ID)
		if q.Currency == "" {
			q.Currency = INR
		}
		if q.Tax.Mode == "" {
			q.Tax.Mode = ModePercentOfBase
		}
		if q.Tax.Regime == "" {
			q.Tax.Regime = TaxNone
		}
		if q.Tax.Treatment == "" {
			q.Tax.Treatment = NoThreshold
		}
		if q.Terms == nil {
			q.Terms = []string{}
		}
		if q.SentMarks == nil {
			q.SentMarks = []SentMark{}
		}
		if q.Days == nil {
			q.Days = []DayBlock{}
		}
		for di := range q.Days {
			d := &q.Days[di]
			note(d.ID)
			if d.FromDay < 1 {
				d.FromDay = 1
			}
			if d.ToDay < d.FromDay {
				d.ToDay = d.FromDay
			}
			if d.Items == nil {
				d.Items = []Item{}
			}
			for ii := range d.Items {
				it := &d.Items[ii]
				note(it.ID)
				if it.Coverage == "" {
					it.Coverage = NotAddressed
				}
				if it.Basis == "" {
					it.Basis = NoCharge
				}
				if it.AppliesTo == "" {
					it.AppliesTo = AllGuests
				}
				if it.Basis != PerUnit {
					it.Quantity = 0
				}
				if it.Basis == NoCharge {
					it.UnitMinor = 0
				}
			}
		}
		sortDays(q.Days)
	}
	r.Seq = highest
}

func sortDays(days []DayBlock) {
	sort.SliceStable(days, func(a, b int) bool {
		if days[a].FromDay != days[b].FromDay {
			return days[a].FromDay < days[b].FromDay
		}
		return days[a].ToDay < days[b].ToDay
	})
}

// ---------- validation ----------

func checkText(field, value string, limit int) error {
	if len(value) > limit {
		return fmt.Errorf("%s is longer than the %d characters this tool stores", field, limit)
	}
	return nil
}

// Validate checks an item and returns it normalised. Unknown values are
// refused here rather than in the browser, because a form is not a trust
// boundary: a select with a mistyped option value, or a request sent by hand,
// has to be stopped by the server.
func (it Item) Validate() (Item, error) {
	if strings.TrimSpace(it.Label) == "" {
		return it, fmt.Errorf("an item needs a label — this is what the guest reads")
	}
	if err := checkText("the item label", it.Label, MaxTextLen); err != nil {
		return it, err
	}
	if err := checkText("the item detail", it.Detail, MaxLongTextLen); err != nil {
		return it, err
	}
	if err := checkText("the unit", it.Unit, 60); err != nil {
		return it, err
	}
	if err := checkText("where the figure came from", it.DerivedFrom, MaxTextLen); err != nil {
		return it, err
	}
	coverage, err := ParseCoverage(string(it.Coverage))
	if err != nil {
		return it, err
	}
	basis, err := ParseBasis(string(it.Basis))
	if err != nil {
		return it, err
	}
	group, err := ParsePaxGroup(string(it.AppliesTo))
	if err != nil {
		return it, err
	}
	if err := CheckAmount(it.UnitMinor); err != nil {
		return it, fmt.Errorf("%s: %w", it.Label, err)
	}
	it.Coverage, it.Basis, it.AppliesTo = coverage, basis, group
	switch basis {
	case PerUnit:
		if it.Quantity < 0 || it.Quantity > MaxQuantity {
			return it, fmt.Errorf("%s: a quantity of %d is outside what this tool prices", it.Label, it.Quantity)
		}
		if strings.TrimSpace(it.Unit) == "" {
			return it, fmt.Errorf("%s: say what the quantity counts — room-nights, vehicle-days, permits — so the line explains itself", it.Label)
		}
	case NoCharge:
		it.UnitMinor, it.Quantity = 0, 0
	default:
		it.Quantity = 0
	}
	return it, nil
}

// Validate checks a day block and returns it normalised.
func (d DayBlock) Validate() (DayBlock, error) {
	if strings.TrimSpace(d.Title) == "" {
		return d, fmt.Errorf("a day block needs a title")
	}
	if err := checkText("the day title", d.Title, MaxTextLen); err != nil {
		return d, err
	}
	if err := checkText("the day summary", d.Summary, MaxLongTextLen); err != nil {
		return d, err
	}
	if d.FromDay < 1 || d.FromDay > MaxItineraryDay {
		return d, fmt.Errorf("day %d is outside an itinerary this tool will build (1 to %d)", d.FromDay, MaxItineraryDay)
	}
	if d.ToDay < d.FromDay {
		d.ToDay = d.FromDay
	}
	if d.ToDay > MaxItineraryDay {
		return d, fmt.Errorf("day %d is outside an itinerary this tool will build (1 to %d)", d.ToDay, MaxItineraryDay)
	}
	if d.Date != "" {
		if _, err := time.Parse("2006-01-02", d.Date); err != nil {
			return d, fmt.Errorf("the date %q on %s is not a date as YYYY-MM-DD", d.Date, d.DayLabel())
		}
	}
	if len(d.Items) > MaxItemsPerDay {
		return d, fmt.Errorf("%s has more than the %d items this tool holds in one block", d.DayLabel(), MaxItemsPerDay)
	}
	items := make([]Item, 0, len(d.Items))
	for _, raw := range d.Items {
		checked, err := raw.Validate()
		if err != nil {
			return d, fmt.Errorf("%s: %w", d.DayLabel(), err)
		}
		items = append(items, checked)
	}
	d.Items = items
	return d, nil
}

// Validate checks a whole quote and returns it normalised.
func (q Quote) Validate() (Quote, error) {
	if strings.TrimSpace(q.Title) == "" {
		return q, fmt.Errorf("a quote needs a title — the trip as the guest would name it")
	}
	for field, value := range map[string]string{
		"the quote title":     q.Title,
		"the reference":       q.Reference,
		"the lead guest name": q.Party.LeadName,
		"the phone number":    q.Party.Phone,
		"the email address":   q.Party.Email,
	} {
		if err := checkText(field, value, MaxTextLen); err != nil {
			return q, err
		}
	}
	if err := checkText("the party note", q.Party.Note, MaxLongTextLen); err != nil {
		return q, err
	}
	currency, err := ParseCurrency(string(q.Currency))
	if err != nil {
		return q, err
	}
	q.Currency = currency
	if q.Party.Adults < 0 || q.Party.Children < 0 {
		return q, fmt.Errorf("a party cannot have a negative number of guests")
	}
	if q.Party.ChargeablePax() > MaxPax {
		return q, fmt.Errorf("a party of %d is larger than this tool quotes for", q.Party.ChargeablePax())
	}
	if q.ValidUntil != "" {
		if _, err := time.Parse("2006-01-02", q.ValidUntil); err != nil {
			return q, fmt.Errorf("the validity date %q is not a date as YYYY-MM-DD", q.ValidUntil)
		}
	}
	if len(q.Days) > MaxDayBlocks {
		return q, fmt.Errorf("an itinerary of more than %d blocks is beyond this tool", MaxDayBlocks)
	}
	days := make([]DayBlock, 0, len(q.Days))
	for _, raw := range q.Days {
		checked, err := raw.Validate()
		if err != nil {
			return q, err
		}
		days = append(days, checked)
	}
	sortDays(days)
	q.Days = days
	if len(q.Terms) > MaxTermsLines {
		return q, fmt.Errorf("more than %d terms is more than this tool prints", MaxTermsLines)
	}
	terms := make([]string, 0, len(q.Terms))
	for _, term := range q.Terms {
		trimmed := strings.TrimSpace(term)
		if trimmed == "" {
			continue
		}
		if err := checkText("a term", trimmed, MaxLongTextLen); err != nil {
			return q, err
		}
		terms = append(terms, trimmed)
	}
	q.Terms = terms
	if err := q.Tax.Validate(); err != nil {
		return q, err
	}
	return q, nil
}

// ---------- register operations ----------

// Find returns a quote by id.
func (r *Register) Find(id string) (Quote, bool) {
	for _, q := range r.Quotes {
		if q.ID == id {
			return q, true
		}
	}
	return Quote{}, false
}

func (r *Register) index(id string) int {
	for i := range r.Quotes {
		if r.Quotes[i].ID == id {
			return i
		}
	}
	return -1
}

// NewQuote starts a quote, carrying the operator's confirmed tax parameters
// onto it. A confirmation travels with the figures it was given for: if the
// operator has confirmed a rate, a new quote starts confirmed on that same
// rate and prints the date it was confirmed, so a stale confirmation is
// visible rather than invisible.
func (r *Register) NewQuote(title string, currency Currency, now time.Time) (Quote, error) {
	if len(r.Quotes) >= MaxQuotes {
		return Quote{}, fmt.Errorf("this register already holds %d quotes; archive some by exporting and removing them", MaxQuotes)
	}
	q := Quote{
		ID:        r.nextID("q"),
		Title:     strings.TrimSpace(title),
		Currency:  currency,
		Days:      []DayBlock{},
		Terms:     []string{},
		Tax:       r.TaxDefault,
		SentMarks: []SentMark{},
		CreatedOn: now.Format("2006-01-02"),
		UpdatedOn: now.Format("2006-01-02"),
	}
	q.Reference = fmt.Sprintf("Q-%s-%s", now.Format("20060102"), strings.ToUpper(q.ID))
	checked, err := q.Validate()
	if err != nil {
		return Quote{}, err
	}
	r.Quotes = append(r.Quotes, checked)
	return checked, nil
}

// PutQuote saves the header of an existing quote — its title, party, currency,
// terms and validity. The day blocks and the tax parameters have their own
// operations and are not touched here.
func (r *Register) PutQuote(in Quote, now time.Time) (Quote, error) {
	at := r.index(in.ID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", in.ID)
	}
	existing := r.Quotes[at]
	existing.Title = in.Title
	existing.Reference = in.Reference
	existing.Party = in.Party
	existing.Currency = in.Currency
	existing.Terms = in.Terms
	existing.ValidUntil = in.ValidUntil
	existing.UpdatedOn = now.Format("2006-01-02")
	checked, err := existing.Validate()
	if err != nil {
		return Quote{}, err
	}
	r.Quotes[at] = checked
	return checked, nil
}

// RemoveQuote deletes a quote. A quote is a working document, not a statutory
// register, so it can be deleted — but what was sent to a guest is recorded in
// the quote's own send marks, and deleting the quote deletes that record too,
// which the interface says before it asks.
func (r *Register) RemoveQuote(id string) bool {
	at := r.index(id)
	if at < 0 {
		return false
	}
	r.Quotes = append(r.Quotes[:at], r.Quotes[at+1:]...)
	return true
}

// PutDay adds or updates a day block. A block with no id is new.
func (r *Register) PutDay(quoteID string, in DayBlock, now time.Time) (Quote, error) {
	at := r.index(quoteID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", quoteID)
	}
	q := r.Quotes[at]
	if in.ID == "" {
		if len(q.Days) >= MaxDayBlocks {
			return Quote{}, fmt.Errorf("this itinerary already has %d blocks", MaxDayBlocks)
		}
		in.ID = r.nextID("d")
		in.Items = []Item{}
		q.Days = append(q.Days, in)
	} else {
		found := false
		for i := range q.Days {
			if q.Days[i].ID == in.ID {
				in.Items = q.Days[i].Items // items have their own operations
				q.Days[i] = in
				found = true
				break
			}
		}
		if !found {
			return Quote{}, fmt.Errorf("no day block with id %q is on this quote", in.ID)
		}
	}
	q.UpdatedOn = now.Format("2006-01-02")
	checked, err := q.Validate()
	if err != nil {
		return Quote{}, err
	}
	r.Quotes[at] = checked
	return checked, nil
}

// RemoveDay deletes a day block and everything in it.
func (r *Register) RemoveDay(quoteID, dayID string, now time.Time) (Quote, error) {
	at := r.index(quoteID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", quoteID)
	}
	q := r.Quotes[at]
	for i := range q.Days {
		if q.Days[i].ID == dayID {
			q.Days = append(q.Days[:i], q.Days[i+1:]...)
			q.UpdatedOn = now.Format("2006-01-02")
			r.Quotes[at] = q
			return q, nil
		}
	}
	return Quote{}, fmt.Errorf("no day block with id %q is on this quote", dayID)
}

// PutItem adds or updates an item inside a day block.
func (r *Register) PutItem(quoteID, dayID string, in Item, now time.Time) (Quote, error) {
	at := r.index(quoteID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", quoteID)
	}
	q := r.Quotes[at]
	day := -1
	for i := range q.Days {
		if q.Days[i].ID == dayID {
			day = i
			break
		}
	}
	if day < 0 {
		return Quote{}, fmt.Errorf("no day block with id %q is on this quote", dayID)
	}
	if in.ID == "" {
		if len(q.Days[day].Items) >= MaxItemsPerDay {
			return Quote{}, fmt.Errorf("%s already holds %d items", q.Days[day].DayLabel(), MaxItemsPerDay)
		}
		in.ID = r.nextID("i")
		q.Days[day].Items = append(q.Days[day].Items, in)
	} else {
		found := false
		for i := range q.Days[day].Items {
			if q.Days[day].Items[i].ID == in.ID {
				q.Days[day].Items[i] = in
				found = true
				break
			}
		}
		if !found {
			return Quote{}, fmt.Errorf("no item with id %q is in %s", in.ID, q.Days[day].DayLabel())
		}
	}
	q.UpdatedOn = now.Format("2006-01-02")
	checked, err := q.Validate()
	if err != nil {
		return Quote{}, err
	}
	r.Quotes[at] = checked
	return checked, nil
}

// RemoveItem deletes an item from a day block.
func (r *Register) RemoveItem(quoteID, dayID, itemID string, now time.Time) (Quote, error) {
	at := r.index(quoteID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", quoteID)
	}
	q := r.Quotes[at]
	for di := range q.Days {
		if q.Days[di].ID != dayID {
			continue
		}
		for ii := range q.Days[di].Items {
			if q.Days[di].Items[ii].ID == itemID {
				q.Days[di].Items = append(q.Days[di].Items[:ii], q.Days[di].Items[ii+1:]...)
				q.UpdatedOn = now.Format("2006-01-02")
				r.Quotes[at] = q
				return q, nil
			}
		}
	}
	return Quote{}, fmt.Errorf("no item with id %q is in day block %q", itemID, dayID)
}

// MoveDay shifts a day block's position in the itinerary by changing its day
// range, keeping the blocks in order. Dragging a block is the operation an
// operator actually performs, and it is a renumbering, not a reordering of a
// list: the day numbers are what the guest reads.
func (r *Register) MoveDay(quoteID, dayID string, fromDay int, now time.Time) (Quote, error) {
	at := r.index(quoteID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", quoteID)
	}
	q := r.Quotes[at]
	for i := range q.Days {
		if q.Days[i].ID == dayID {
			span := q.Days[i].Span()
			q.Days[i].FromDay = fromDay
			q.Days[i].ToDay = fromDay + span - 1
			q.UpdatedOn = now.Format("2006-01-02")
			checked, err := q.Validate()
			if err != nil {
				return Quote{}, err
			}
			r.Quotes[at] = checked
			return checked, nil
		}
	}
	return Quote{}, fmt.Errorf("no day block with id %q is on this quote", dayID)
}

// SetTaxParams saves a quote's tax parameters. Changing any FIGURE clears the
// confirmation: an operator who edits a rate has to confirm the new one, and
// cannot inherit the assurance given for the old one. Correcting a note or a
// name does not clear it.
func (r *Register) SetTaxParams(quoteID string, in TaxParams, now time.Time) (Quote, error) {
	at := r.index(quoteID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", quoteID)
	}
	if err := in.Validate(); err != nil {
		return Quote{}, err
	}
	q := r.Quotes[at]
	if !q.Tax.SameFigures(in) {
		in.Confirmed, in.ConfirmedBy, in.ConfirmedOn = false, "", ""
	} else {
		in.Confirmed, in.ConfirmedBy, in.ConfirmedOn = q.Tax.Confirmed, q.Tax.ConfirmedBy, q.Tax.ConfirmedOn
	}
	q.Tax = in
	q.UpdatedOn = now.Format("2006-01-02")
	r.Quotes[at] = q
	return q, nil
}

// ConfirmTax records the operator's confirmation of a quote's tax figures, and
// keeps them as the register's default for the next quote.
func (r *Register) ConfirmTax(quoteID, by string, now time.Time) (Quote, error) {
	at := r.index(quoteID)
	if at < 0 {
		return Quote{}, fmt.Errorf("no quote with id %q is on this register", quoteID)
	}
	q := r.Quotes[at]
	params := q.Tax
	if err := params.Confirm(by, now); err != nil {
		return Quote{}, err
	}
	q.Tax = params
	q.UpdatedOn = now.Format("2006-01-02")
	r.Quotes[at] = q
	r.TaxDefault = params
	return q, nil
}

// SetOperator saves the agency's own details.
func (r *Register) SetOperator(in Operator) error {
	for field, value := range map[string]string{
		"the operator name": in.Name, "the tagline": in.Tagline, "the phone number": in.Phone,
		"the email address": in.Email, "the website": in.Website, "the registration note": in.Registry,
	} {
		if err := checkText(field, value, MaxTextLen); err != nil {
			return err
		}
	}
	if err := checkText("the address", in.Address, MaxLongTextLen); err != nil {
		return err
	}
	if in.Accent != "" && !isHexColour(in.Accent) {
		return fmt.Errorf("%q is not a colour as #rrggbb", in.Accent)
	}
	r.Operator = in
	return nil
}

func isHexColour(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}
