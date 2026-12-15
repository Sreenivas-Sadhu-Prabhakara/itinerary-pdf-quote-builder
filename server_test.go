package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/itinerary-pdf-quote-builder/internal/quote"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "quotes.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	s := NewServer(store, fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html>")}})
	s.now = func() time.Time { return time.Date(2026, time.March, 2, 10, 0, 0, 0, time.UTC) }
	return s
}

func call(t *testing.T, s *Server, method, target string, body any) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, reader)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			// Not every response is an object; the callers that care decode
			// their own shape.
			return rec, nil
		}
	}
	return rec, out
}

func TestStateCarriesExplicitOptionValues(t *testing.T) {
	s := testServer(t)
	rec, _ := call(t, s, "GET", "/api/state", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var state struct {
		Options map[string][]struct {
			Value string `json:"value"`
			Label string `json:"label"`
		} `json:"options"`
		TaxDefault  quote.TaxParams `json:"taxDefault"`
		TaxBlockers []string        `json:"taxBlockers"`
		TaxToolLink string          `json:"taxToolLink"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for name, options := range state.Options {
		if len(options) == 0 {
			t.Errorf("the %s list is empty", name)
		}
		for _, o := range options {
			if strings.TrimSpace(o.Value) == "" {
				t.Errorf("the %s list has an option with no value: %q", name, o.Label)
			}
			if o.Value == o.Label {
				t.Errorf("the %s option %q submits its own label", name, o.Value)
			}
		}
	}
	if state.TaxDefault.RateBasisPoints != 0 || state.TaxDefault.Confirmed {
		t.Error("the state must ship no rate and no confirmation")
	}
	if len(state.TaxBlockers) == 0 {
		t.Error("an empty parameter set must report what is missing")
	}
	if !strings.Contains(state.TaxToolLink, "travel-tax-all-quoter-tcs-tieza") {
		t.Errorf("the state must point at the companion tax tool, got %q", state.TaxToolLink)
	}
}

func TestQuoteLifecycleOverTheAPI(t *testing.T) {
	s := testServer(t)

	rec, _ := call(t, s, "POST", "/api/quote", map[string]string{"title": "Palawan 4 nights", "currency": "PHP"})
	if rec.Code != http.StatusOK {
		t.Fatalf("new quote: %d %s", rec.Code, rec.Body)
	}
	var created quote.Quote
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created.ID == "" {
		t.Fatal("no id")
	}

	rec, _ = call(t, s, "PUT", "/api/day", map[string]any{
		"quote": created.ID, "fromDay": 1, "toDay": 2, "title": "Arrival and El Nido",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("put day: %d %s", rec.Code, rec.Body)
	}
	var afterDay quoteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &afterDay); err != nil {
		t.Fatalf("decode: %v", err)
	}
	dayID := afterDay.Quote.Days[0].ID

	// An amount arrives as the operator typed it and is parsed here.
	rec, _ = call(t, s, "PUT", "/api/item", map[string]any{
		"quote": created.ID, "day": dayID, "label": "Island hopping",
		"coverage": "included", "basis": "per-pax", "unitAmount": "1,250.50",
		"appliesTo": "all-guests", "derivedFrom": "Boat operator rate card",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("put item: %d %s", rec.Code, rec.Body)
	}
	var afterItem quoteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &afterItem); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := afterItem.Quote.Days[0].Items[0].UnitMinor; got != 125_050 {
		t.Fatalf("unit minor = %d, want 125050 centavos", got)
	}
	if afterItem.Document.Status != quote.StatusDraftTaxUnverified {
		t.Fatal("a new quote's tax line is unverified, so the document is a draft")
	}

	// The data file is written as it goes.
	raw, err := os.ReadFile(s.store.Path())
	if err != nil {
		t.Fatalf("the register was not saved: %v", err)
	}
	if !bytes.Contains(raw, []byte("Island hopping")) {
		t.Error("the saved file does not hold the item")
	}
}

func TestServerRefusesAnOptionLabelSubmittedAsAValue(t *testing.T) {
	s := testServer(t)
	rec, _ := call(t, s, "POST", "/api/quote", map[string]string{"title": "x", "currency": "INR"})
	var created quote.Quote
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	rec, _ = call(t, s, "PUT", "/api/day", map[string]any{"quote": created.ID, "fromDay": 1, "title": "Day one"})
	var afterDay quoteResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &afterDay)
	dayID := afterDay.Quote.Days[0].ID

	bad := []map[string]any{
		{"coverage": "Included — the price covers it"},
		{"basis": "Per guest — times a head count"},
		{"appliesTo": "— choose —"},
		{"unitAmount": "about 1200"},
	}
	for _, override := range bad {
		body := map[string]any{
			"quote": created.ID, "day": dayID, "label": "Lunch",
			"coverage": "included", "basis": "per-group", "unitAmount": "100",
		}
		for k, v := range override {
			body[k] = v
		}
		rec, out := call(t, s, "PUT", "/api/item", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%v was accepted with status %d", override, rec.Code)
			continue
		}
		if out == nil || out["error"] == nil {
			t.Errorf("%v was refused without saying why", override)
		}
	}
}

func TestTaxConfirmationOverTheAPI(t *testing.T) {
	s := testServer(t)
	rec, _ := call(t, s, "POST", "/api/quote", map[string]string{"title": "Europe package", "currency": "INR"})
	var created quote.Quote
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// Confirming before the figures are complete must be refused.
	rec, out := call(t, s, "POST", "/api/tax/confirm", map[string]string{"quote": created.ID, "by": "R. Operator"})
	if rec.Code == http.StatusOK {
		t.Fatal("an empty parameter set must not be confirmable")
	}
	if out["error"] == nil {
		t.Error("the refusal must say what is missing")
	}

	rec, _ = call(t, s, "PUT", "/api/tax", map[string]string{
		"quote": created.ID, "regime": "in-tcs-206c-1g", "mode": "percent-of-base",
		"ratePercent": "0.5", "treatment": "excess-only", "threshold": "700000",
		"sourceNote": "The notification the operator read", "effectiveFrom": "2026-04-01",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("put tax: %d %s", rec.Code, rec.Body)
	}
	var afterTax quoteResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &afterTax)
	if afterTax.Quote.Tax.RateBasisPoints != 50 {
		t.Fatalf("0.5 per cent = %d basis points, want 50", afterTax.Quote.Tax.RateBasisPoints)
	}
	if afterTax.Quote.Tax.ThresholdMinor != 70_000_000 {
		t.Fatalf("threshold = %d paise", afterTax.Quote.Tax.ThresholdMinor)
	}
	if afterTax.Document.Status != quote.StatusDraftTaxUnverified {
		t.Fatal("typing the figures in is not confirming them")
	}

	rec, _ = call(t, s, "POST", "/api/tax/confirm", map[string]string{"quote": created.ID, "by": "R. Operator"})
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	var confirmed quoteResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &confirmed)
	if confirmed.Document.Status != quote.StatusReady {
		t.Fatalf("status = %q after confirmation", confirmed.Document.Status)
	}
	if confirmed.Document.Stamp != "" {
		t.Errorf("the draft stamp must go: %q", confirmed.Document.Stamp)
	}
}

func TestWhatsAppIsPreparedNeverSent(t *testing.T) {
	s := testServer(t)
	rec, _ := call(t, s, "POST", "/api/quote", map[string]string{"title": "Kerala", "currency": "INR"})
	var created quote.Quote
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	rec, _ = call(t, s, "PUT", "/api/quote", map[string]any{
		"id": created.ID, "title": "Kerala", "currency": "INR",
		"leadName": "A. Guest", "phone": "+919812345678", "adults": 2,
		"terms": "Rates hold until the validity date.\n",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("put quote: %d %s", rec.Code, rec.Body)
	}

	rec, _ = call(t, s, "POST", "/api/whatsapp?quote="+created.ID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("prepare: %d %s", rec.Code, rec.Body)
	}
	var prepared preparedResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &prepared); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if prepared.Prepared.Status != "prepared" {
		t.Fatalf("status = %q", prepared.Prepared.Status)
	}
	if len(prepared.Quote.SentMarks) != 0 {
		t.Fatal("preparing a message must not record a send")
	}
	if !strings.HasPrefix(prepared.Prepared.Link, "https://wa.me/") {
		t.Fatalf("link = %q", prepared.Prepared.Link)
	}

	// Marking it sent is a separate, attributed act.
	rec, _ = call(t, s, "POST", "/api/sent", map[string]string{
		"quote": created.ID, "channel": "whatsapp", "by": "R. Operator",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("mark sent: %d %s", rec.Code, rec.Body)
	}
	var sent quoteResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sent)
	if len(sent.Quote.SentMarks) != 1 {
		t.Fatal("the send mark was not recorded")
	}
}

func TestMissingQuoteIsNotFound(t *testing.T) {
	s := testServer(t)
	for _, target := range []string{"/api/quote?id=q99", "/api/document?quote=q99"} {
		rec, out := call(t, s, "GET", target, nil)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", target, rec.Code)
		}
		if out["error"] == nil {
			t.Errorf("%s returned no error message", target)
		}
	}
}

func TestUnknownFieldsAreRefused(t *testing.T) {
	s := testServer(t)
	rec, _ := call(t, s, "POST", "/api/quote", map[string]any{"title": "x", "currency": "INR", "total": "999"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a body with a field the API does not have must be refused, got %d", rec.Code)
	}
}
