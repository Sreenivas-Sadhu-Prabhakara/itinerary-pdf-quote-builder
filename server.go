package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/itinerary-pdf-quote-builder/internal/quote"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: a quote is a few dozen short fields.
const maxBodyBytes = 2 << 20 // 2 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
//
// Every amount and every rate arrives as a STRING, exactly as the operator
// typed it, and is parsed here into integer minor units or basis points. No
// money arithmetic happens in the browser, and no money value is ever a JSON
// number on the way in.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's guest list.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/quote", s.handleQuote)
	s.mux.HandleFunc("GET /api/document", s.handleDocument)

	s.mux.HandleFunc("POST /api/quote", s.handleNewQuote)
	s.mux.HandleFunc("PUT /api/quote", s.handlePutQuote)
	s.mux.HandleFunc("DELETE /api/quote", s.handleDeleteQuote)

	s.mux.HandleFunc("PUT /api/day", s.handlePutDay)
	s.mux.HandleFunc("DELETE /api/day", s.handleDeleteDay)
	s.mux.HandleFunc("POST /api/day/move", s.handleMoveDay)

	s.mux.HandleFunc("PUT /api/item", s.handlePutItem)
	s.mux.HandleFunc("DELETE /api/item", s.handleDeleteItem)

	s.mux.HandleFunc("PUT /api/tax", s.handlePutTax)
	s.mux.HandleFunc("POST /api/tax/confirm", s.handleConfirmTax)

	s.mux.HandleFunc("POST /api/whatsapp", s.handlePrepareWhatsApp)
	s.mux.HandleFunc("POST /api/sent", s.handleMarkSent)

	s.mux.HandleFunc("PUT /api/operator", s.handlePutOperator)
}

// ---------- reads ----------

type option struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Note  string `json:"note"`
}

type quoteSummary struct {
	ID        string               `json:"id"`
	Reference string               `json:"reference"`
	Title     string               `json:"title"`
	Lead      string               `json:"lead"`
	Currency  quote.Currency       `json:"currency"`
	Days      int                  `json:"days"`
	Total     string               `json:"total"`
	Status    quote.DocumentStatus `json:"status"`
	Stamp     string               `json:"stamp"`
	ToResolve int                  `json:"toResolve"`
	UpdatedOn string               `json:"updatedOn"`
	SentMarks int                  `json:"sentMarks"`
}

type stateResponse struct {
	Today        string              `json:"today"`
	DataFile     string              `json:"dataFile"`
	Operator     quote.Operator      `json:"operator"`
	TaxDefault   quote.TaxParams     `json:"taxDefault"`
	TaxBlockers  []string            `json:"taxBlockers"`
	Quotes       []quoteSummary      `json:"quotes"`
	Options      map[string][]option `json:"options"`
	TaxToolLink  string              `json:"taxToolLink"`
	RoundingRule string              `json:"roundingRule"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:        s.now().Format("2006-01-02"),
		DataFile:     s.store.Path(),
		Quotes:       []quoteSummary{},
		Options:      formOptions(s.now().Format("2006-01-02")),
		TaxToolLink:  quote.TaxToolURL,
		RoundingRule: quote.RoundingRule,
	}
	s.store.Read(func(register *quote.Register) {
		out.Operator = register.Operator
		out.TaxDefault = register.TaxDefault
		out.TaxBlockers = register.TaxDefault.ConfirmationBlockers()
		for _, q := range register.Quotes {
			doc := quote.Build(q, register.Operator, s.now())
			out.Quotes = append(out.Quotes, quoteSummary{
				ID: q.ID, Reference: q.Reference, Title: q.Title, Lead: q.Party.LeadName,
				Currency: q.Currency, Days: len(q.Days), Total: doc.Totals.GrandTotal,
				Status: doc.Status, Stamp: doc.Stamp, ToResolve: doc.MustResolve,
				UpdatedOn: q.UpdatedOn, SentMarks: len(q.SentMarks),
			})
		}
	})
	if out.TaxBlockers == nil {
		out.TaxBlockers = []string{}
	}
	writeJSON(w, http.StatusOK, out)
}

// formOptions is the one place the interface's selects get their values from,
// so an option can never carry a label as its value: the browser asks for the
// list and the server validates whatever comes back against the same source.
func formOptions(today string) map[string][]option {
	return map[string][]option{
		"coverage": {
			{Value: string(quote.Included), Label: "Included — the price covers it"},
			{Value: string(quote.Excluded), Label: "Not included — the quote says so"},
			{Value: string(quote.NotAddressed), Label: "Not addressed — nobody has said", Note: "This is reported before you send."},
		},
		"basis": {
			{Value: string(quote.NoCharge), Label: "No charge on this line"},
			{Value: string(quote.PerGroup), Label: "Per group — charged once"},
			{Value: string(quote.PerPax), Label: "Per guest — times a head count"},
			{Value: string(quote.PerUnit), Label: "Per unit — times a quantity you name"},
		},
		"appliesTo": {
			{Value: string(quote.AllGuests), Label: "All chargeable guests"},
			{Value: string(quote.AdultsOnly), Label: "Adults only"},
			{Value: string(quote.ChildrenOnly), Label: "Children only"},
		},
		"currency": {
			{Value: string(quote.INR), Label: "Indian rupee (₹, paise)"},
			{Value: string(quote.PHP), Label: "Philippine peso (₱, centavos)"},
		},
		"regime": {
			{Value: string(quote.TaxNone), Label: "No statutory tax line", Note: quote.TaxNone.Instrument(today)},
			{Value: string(quote.TaxTCS), Label: "India — " + quote.TaxTCS.Label(today), Note: quote.TaxTCS.Instrument(today)},
			{Value: string(quote.TaxTravelTax), Label: "Philippines — travel tax (TIEZA)", Note: quote.TaxTravelTax.Instrument(today)},
		},
		"mode": {
			{Value: string(quote.ModePercentOfBase), Label: "A percentage of the package price"},
			{Value: string(quote.ModeFlatPerPassenger), Label: "A flat amount for each taxable passenger"},
		},
		"treatment": {
			{Value: string(quote.NoThreshold), Label: "No threshold — the rate applies from the first rupee or peso"},
			{Value: string(quote.WholeBaseAboveThreshold), Label: "Whole price once the threshold is reached"},
			{Value: string(quote.ExcessOverThreshold), Label: "Only the part above the threshold"},
		},
		"channel": {
			{Value: "whatsapp", Label: "WhatsApp"},
			{Value: "email", Label: "Email"},
			{Value: "printed", Label: "Printed or handed over"},
			{Value: "other", Label: "Another way"},
		},
	}
}

type quoteResponse struct {
	Quote    quote.Quote    `json:"quote"`
	Document quote.Document `json:"document"`
}

func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	var out quoteResponse
	found := false
	s.store.Read(func(register *quote.Register) {
		q, ok := register.Find(id)
		if !ok {
			return
		}
		found = true
		out.Quote = q
		out.Document = quote.Build(q, register.Operator, s.now())
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no quote with id %q is on this register", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDocument(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("quote"))
	var out quote.Document
	found := false
	s.store.Read(func(register *quote.Register) {
		q, ok := register.Find(id)
		if !ok {
			return
		}
		found = true
		out = quote.Build(q, register.Operator, s.now())
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no quote with id %q is on this register", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

type newQuoteRequest struct {
	Title    string `json:"title"`
	Currency string `json:"currency"`
}

func (s *Server) handleNewQuote(w http.ResponseWriter, r *http.Request) {
	var in newQuoteRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	currency, err := quote.ParseCurrency(in.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var created quote.Quote
	if err := s.store.Write(func(register *quote.Register) error {
		var err error
		created, err = register.NewQuote(in.Title, currency, s.now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, created)
}

type quoteRequest struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Reference  string `json:"reference"`
	Currency   string `json:"currency"`
	LeadName   string `json:"leadName"`
	Phone      string `json:"phone"`
	Email      string `json:"email"`
	Adults     int    `json:"adults"`
	Children   int    `json:"children"`
	PartyNote  string `json:"partyNote"`
	ValidUntil string `json:"validUntil"`
	Terms      string `json:"terms"`
}

func (s *Server) handlePutQuote(w http.ResponseWriter, r *http.Request) {
	var in quoteRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	currency, err := quote.ParseCurrency(in.Currency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved quote.Quote
	if err := s.store.Write(func(register *quote.Register) error {
		var err error
		saved, err = register.PutQuote(quote.Quote{
			ID: in.ID, Title: in.Title, Reference: in.Reference, Currency: currency,
			Party: quote.Party{
				LeadName: in.LeadName, Phone: in.Phone, Email: in.Email,
				Adults: in.Adults, Children: in.Children, Note: in.PartyNote,
			},
			ValidUntil: in.ValidUntil,
			Terms:      splitLines(in.Terms),
		}, s.now())
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteQuote(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(register *quote.Register) error {
		if !register.RemoveQuote(id) {
			return fmt.Errorf("no quote with id %q is on this register", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

type dayRequest struct {
	Quote   string `json:"quote"`
	ID      string `json:"id"`
	FromDay int    `json:"fromDay"`
	ToDay   int    `json:"toDay"`
	Date    string `json:"date"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

func (s *Server) handlePutDay(w http.ResponseWriter, r *http.Request) {
	var in dayRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeQuote(w, func(register *quote.Register) (quote.Quote, error) {
		return register.PutDay(in.Quote, quote.DayBlock{
			ID: in.ID, FromDay: in.FromDay, ToDay: in.ToDay,
			Date: in.Date, Title: in.Title, Summary: in.Summary,
		}, s.now())
	})
}

func (s *Server) handleDeleteDay(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	s.writeQuote(w, func(register *quote.Register) (quote.Quote, error) {
		return register.RemoveDay(query.Get("quote"), query.Get("id"), s.now())
	})
}

func (s *Server) handleMoveDay(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	fromDay, err := strconv.Atoi(strings.TrimSpace(query.Get("fromDay")))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a day number", query.Get("fromDay")))
		return
	}
	s.writeQuote(w, func(register *quote.Register) (quote.Quote, error) {
		return register.MoveDay(query.Get("quote"), query.Get("id"), fromDay, s.now())
	})
}

type itemRequest struct {
	Quote       string `json:"quote"`
	Day         string `json:"day"`
	ID          string `json:"id"`
	Label       string `json:"label"`
	Detail      string `json:"detail"`
	Coverage    string `json:"coverage"`
	Basis       string `json:"basis"`
	UnitAmount  string `json:"unitAmount"`
	Quantity    int64  `json:"quantity"`
	Unit        string `json:"unit"`
	AppliesTo   string `json:"appliesTo"`
	DerivedFrom string `json:"derivedFrom"`
}

func (s *Server) handlePutItem(w http.ResponseWriter, r *http.Request) {
	var in itemRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// Every selection is parsed against the same list the interface was given,
	// so a form that submitted a label instead of a value is refused here.
	coverage, err := quote.ParseCoverage(in.Coverage)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	basis, err := quote.ParseBasis(in.Basis)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	appliesTo, err := quote.ParsePaxGroup(in.AppliesTo)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	unitMinor, err := quote.ParseAmountMinor(in.UnitAmount)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeQuote(w, func(register *quote.Register) (quote.Quote, error) {
		return register.PutItem(in.Quote, in.Day, quote.Item{
			ID: in.ID, Label: in.Label, Detail: in.Detail,
			Coverage: coverage, Basis: basis, UnitMinor: unitMinor,
			Quantity: in.Quantity, Unit: in.Unit, AppliesTo: appliesTo,
			DerivedFrom: in.DerivedFrom,
		}, s.now())
	})
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	s.writeQuote(w, func(register *quote.Register) (quote.Quote, error) {
		return register.RemoveItem(query.Get("quote"), query.Get("day"), query.Get("id"), s.now())
	})
}

type taxRequest struct {
	Quote         string `json:"quote"`
	Regime        string `json:"regime"`
	Mode          string `json:"mode"`
	RatePercent   string `json:"ratePercent"`
	Threshold     string `json:"threshold"`
	Treatment     string `json:"treatment"`
	FlatAmount    string `json:"flatAmount"`
	TaxablePax    string `json:"taxablePax"`
	PaxNote       string `json:"paxNote"`
	EffectiveFrom string `json:"effectiveFrom"`
	SourceNote    string `json:"sourceNote"`
	NoneReason    string `json:"noneReason"`
}

func (s *Server) handlePutTax(w http.ResponseWriter, r *http.Request) {
	var in taxRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	regime, err := quote.ParseRegime(in.Regime)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	mode, err := quote.ParseMode(in.Mode)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	treatment, err := quote.ParseThresholdTreatment(in.Treatment)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// A rate typed as per cent is read the same way as an amount: two
	// decimal places, exactly, as integer hundredths — so 0.5 is 50 basis
	// points and never 0.49999999.
	rateBP, err := quote.ParseAmountMinor(in.RatePercent)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("the rate: %w", err))
		return
	}
	threshold, err := quote.ParseAmountMinor(in.Threshold)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("the threshold: %w", err))
		return
	}
	flat, err := quote.ParseAmountMinor(in.FlatAmount)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("the per-passenger amount: %w", err))
		return
	}
	params := quote.TaxParams{
		Regime: regime, Mode: mode, RateBasisPoints: rateBP,
		ThresholdMinor: threshold, Treatment: treatment, FlatMinor: flat,
		PaxNote: in.PaxNote, EffectiveFrom: strings.TrimSpace(in.EffectiveFrom),
		SourceNote: in.SourceNote, NoneReason: in.NoneReason,
	}
	if raw := strings.TrimSpace(in.TaxablePax); raw != "" {
		pax, err := strconv.Atoi(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a number of passengers", raw))
			return
		}
		params.TaxablePax = &pax
	}
	s.writeQuote(w, func(register *quote.Register) (quote.Quote, error) {
		return register.SetTaxParams(in.Quote, params, s.now())
	})
}

type confirmRequest struct {
	Quote string `json:"quote"`
	By    string `json:"by"`
}

func (s *Server) handleConfirmTax(w http.ResponseWriter, r *http.Request) {
	var in confirmRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeQuote(w, func(register *quote.Register) (quote.Quote, error) {
		return register.ConfirmTax(in.Quote, in.By, s.now())
	})
}

type preparedResponse struct {
	Prepared quote.Prepared `json:"prepared"`
	Quote    quote.Quote    `json:"quote"`
}

// handlePrepareWhatsApp writes the message and saves it. It does not send
// anything: this tool makes no outbound connection, and the response says so
// in its status field, which is always "prepared".
func (s *Server) handlePrepareWhatsApp(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("quote"))
	var out preparedResponse
	if err := s.store.Write(func(register *quote.Register) error {
		q, ok := register.Find(id)
		if !ok {
			return fmt.Errorf("no quote with id %q is on this register", id)
		}
		out.Prepared = quote.PrepareWhatsApp(quote.Build(q, register.Operator, s.now()), s.now())
		saved, err := register.SavePrepared(id, out.Prepared)
		if err != nil {
			return err
		}
		out.Quote = saved
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type sentRequest struct {
	Quote   string `json:"quote"`
	Channel string `json:"channel"`
	By      string `json:"by"`
	Note    string `json:"note"`
}

func (s *Server) handleMarkSent(w http.ResponseWriter, r *http.Request) {
	var in sentRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeQuote(w, func(register *quote.Register) (quote.Quote, error) {
		return register.MarkSent(in.Quote, in.Channel, in.By, in.Note, s.now())
	})
}

func (s *Server) handlePutOperator(w http.ResponseWriter, r *http.Request) {
	var in quote.Operator
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *quote.Register) error {
		return register.SetOperator(in)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// writeQuote runs one register operation and answers with the quote and its
// rebuilt document, so the interface always redraws from figures the server
// computed rather than from anything the browser worked out.
func (s *Server) writeQuote(w http.ResponseWriter, fn func(*quote.Register) (quote.Quote, error)) {
	var out quoteResponse
	if err := s.store.Write(func(register *quote.Register) error {
		saved, err := fn(register)
		if err != nil {
			return err
		}
		out.Quote = saved
		out.Document = quote.Build(saved, register.Operator, s.now())
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// splitLines turns a textarea of terms into one term per line.
func splitLines(raw string) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
