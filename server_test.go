package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/ph-export-sales-vat-zero-rating/internal/zerorate"
)

func newTestServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "claim.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	srv := NewServer(store, ui)
	srv.today = func() time.Time { return time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC) }
	return srv, store
}

func do(t *testing.T, srv *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(method, target, reader))
	return rec
}

func sale() map[string]any {
	return map[string]any{
		"invoice":     map[string]string{"number": "INV-1", "date": "2025-04-15", "title": "invoice", "buyer": "B", "country": "DE", "currency": "USD", "amountFC": "10,000.00", "rate": "56.50", "amountPHP": ""},
		"declaration": map[string]string{"number": "ED-1", "date": "2025-04-16", "currency": "USD", "valueFC": "10,000.00", "explainedFC": "", "explainedReason": ""},
		"transport":   map[string]string{"kind": "bl", "number": "BL-1", "date": "2025-04-18"},
		"remittances": []map[string]string{{"bank": "Bank", "ref": "TT-1", "date": "2025-05-30", "currency": "USD", "creditFC": "10,000.00", "allocatedFC": "10,000.00", "chargesFC": "", "pesoCredited": ""}},
		"notes":       "",
	}
}

func TestSaveSaleAndWorkOutTheClaim(t *testing.T) {
	srv, _ := newTestServer(t)
	if rec := do(t, srv, "PUT", "/api/sale", sale()); rec.Code != 200 {
		t.Fatalf("PUT sale %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, srv, "PUT", "/api/purchase", map[string]string{"supplier": "S", "invoice": "P-1", "date": "2025-05-01", "netPHP": "100,000.00", "vatPHP": "12,000.00", "attribution": "common"}); rec.Code != 200 {
		t.Fatalf("PUT purchase %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, srv, "PUT", "/api/quarter", map[string]string{"end": "2025-06-30", "zeroRatedSales": "565,000.00", "taxableSales": "0", "exemptSales": "0", "outputVAT": "0", "embCert": "", "notes": ""}); rec.Code != 200 {
		t.Fatalf("PUT quarter %d %s", rec.Code, rec.Body)
	}
	rec := do(t, srv, "GET", "/api/claim?end=2025-06-30", nil)
	var c zerorate.Claim
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// All sales are export sales, so all the common input VAT is refundable.
	if c.Claimable != 1200000 || len(c.Blocked) != 0 {
		t.Fatalf("claimable %s blocked %v", c.Claimable, c.Blocked)
	}
	csv := do(t, srv, "GET", "/api/packet.csv?end=2025-06-30&section=sales", nil)
	if csv.Code != 200 || !strings.Contains(csv.Header().Get("Content-Disposition"), "vat-refund-2025-06-30-sales.csv") {
		t.Fatalf("csv %d %v", csv.Code, csv.Header())
	}
}

func TestBadAmountIsRefusedAndNothingSaved(t *testing.T) {
	srv, store := newTestServer(t)
	in := sale()
	in["invoice"].(map[string]string)["amountFC"] = "10,00"
	rec := do(t, srv, "PUT", "/api/sale", in)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "10,00") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	store.Read(func(r *zerorate.Register) {
		if len(r.Sales) != 0 {
			t.Error("a refused sale was saved")
		}
	})
}

func TestUnknownSelectionsAreRefused(t *testing.T) {
	srv, _ := newTestServer(t)
	if rec := do(t, srv, "PUT", "/api/purchase", map[string]string{"supplier": "S", "invoice": "P-1", "date": "2025-05-01", "netPHP": "1", "vatPHP": "0.12", "attribution": "— choose —"}); rec.Code != 400 {
		t.Errorf("unknown attribution accepted: %d", rec.Code)
	}
	if rec := do(t, srv, "PUT", "/api/claimant", map[string]string{"name": "X", "size": "huge"}); rec.Code != 400 {
		t.Errorf("unknown size accepted: %d", rec.Code)
	}
	if rec := do(t, srv, "PUT", "/api/param", map[string]string{"key": "claim-years", "value": "2,5"}); rec.Code != 400 {
		t.Errorf("bad param accepted: %d", rec.Code)
	}
}

func TestConfirmRefusesAFigureThatChangedMeanwhile(t *testing.T) {
	srv, store := newTestServer(t)
	do(t, srv, "PUT", "/api/param", map[string]string{"key": "claim-years", "value": "3"})
	if rec := do(t, srv, "POST", "/api/param/confirm", map[string]string{"key": "claim-years", "value": "2"}); rec.Code != http.StatusConflict {
		t.Fatalf("stale confirm accepted: %d", rec.Code)
	}
	if rec := do(t, srv, "POST", "/api/param/confirm", map[string]string{"key": "claim-years", "value": "3"}); rec.Code != 200 {
		t.Fatalf("confirm %d %s", rec.Code, rec.Body)
	}
	store.Read(func(r *zerorate.Register) {
		if !r.Settings.IsConfirmed("claim-years") {
			t.Error("not confirmed")
		}
	})
}

func TestQuarterMustEndOnAMonthEnd(t *testing.T) {
	srv, _ := newTestServer(t)
	if rec := do(t, srv, "GET", "/api/claim?end=2025-06-15", nil); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
}
