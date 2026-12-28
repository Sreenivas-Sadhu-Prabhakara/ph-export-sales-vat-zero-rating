package zerorate

import (
	"testing"
	"time"
)

var testToday = time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)

func m(v Minor) *Minor { return &v }

// fullSale is the first sale of the worked example: USD 10,000.00 at 56.50,
// an FOB declaration of USD 9,500.00 with USD 500.00 freight and insurance
// explained, and one remittance of USD 9,980.00 after USD 20.00 charges.
func fullSale() SaleInput {
	return SaleInput{
		Invoice: InvoiceInput{Number: "INV-0101", Date: "2025-04-15", Title: "invoice", Buyer: "Example Buyer GmbH", Country: "DE",
			Currency: "USD", AmountFC: "10,000.00", Rate: "56.50", AmountPHP: "565,000.00"},
		Declaration: DeclarationInput{Number: "ED-2025-0001", Date: "2025-04-16", Currency: "USD", ValueFC: "9,500.00",
			ExplainedFC: "500.00", ExplainedReason: "freight and insurance on a CIF invoice"},
		Transport: Transport{Kind: "bl", Number: "BL-778", Date: "2025-04-18"},
		Remittances: []RemittanceInput{{Bank: "Example Bank", Ref: "TT-0001", Date: "2025-05-30", Currency: "USD",
			CreditFC: "9,980.00", AllocatedFC: "9,980.00", ChargesFC: "20.00", PesoCredited: "568,860.00"}},
	}
}

// partSale is the second sale: invoiced and shipped, not yet paid.
func partSale() SaleInput {
	return SaleInput{
		Invoice: InvoiceInput{Number: "INV-0102", Date: "2025-05-20", Title: "invoice", Buyer: "Other Buyer Ltd", Country: "JP",
			Currency: "USD", AmountFC: "6,000.00", Rate: "57.00"},
		Declaration: DeclarationInput{Number: "ED-2025-0002", Date: "2025-05-21", Currency: "USD", ValueFC: "6,000.00"},
		Transport:   Transport{Kind: "awb", Number: "AWB 123-456", Date: "2025-05-22"},
	}
}

func mustSale(t *testing.T, r *Register, in SaleInput) string {
	t.Helper()
	s, err := BuildSale(in, testToday)
	if err != nil {
		t.Fatalf("BuildSale: %v", err)
	}
	id, err := r.PutSale(s, testToday)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func mustPurchase(t *testing.T, r *Register, in PurchaseInput) {
	t.Helper()
	p, err := BuildPurchase(in, testToday)
	if err != nil {
		t.Fatalf("BuildPurchase: %v", err)
	}
	if _, err := r.PutPurchase(p, testToday); err != nil {
		t.Fatal(err)
	}
}

// example builds the worked example of the docs page.
func example(t *testing.T) *Register {
	t.Helper()
	r := New()
	mustSale(t, r, fullSale())
	mustSale(t, r, partSale())
	mustPurchase(t, r, PurchaseInput{Supplier: "Raw material supplier", Invoice: "A-1", Date: "2025-04-05", NetPHP: "500,000.00", VATPHP: "60,000.00", Attribution: AttrZeroRated})
	mustPurchase(t, r, PurchaseInput{Supplier: "Power company", Invoice: "E-9", Date: "2025-05-10", NetPHP: "200,000.00", VATPHP: "24,000.00", Attribution: AttrCommon})
	mustPurchase(t, r, PurchaseInput{Supplier: "Local packaging", Invoice: "L-3", Date: "2025-06-02", NetPHP: "50,000.00", VATPHP: "6,000.00", Attribution: AttrTaxable})
	mustPurchase(t, r, PurchaseInput{Supplier: "Feed supplier", Invoice: "F-2", Date: "2025-06-20", NetPHP: "10,000.00", VATPHP: "1,200.00", Attribution: AttrExempt})
	mustPurchase(t, r, PurchaseInput{Supplier: "Out of quarter", Invoice: "X-1", Date: "2025-07-01", NetPHP: "100.00", VATPHP: "12.00", Attribution: AttrZeroRated})
	q, err := BuildQuarter(QuarterInput{End: "2025-06-30", ZeroRatedSales: "907,000.00", TaxableSales: "200,000.00", ExemptSales: "93,000.00", OutputVAT: "24,000.00", EMBCert: "EMB-CERT-1"})
	if err != nil {
		t.Fatal(err)
	}
	r.PutQuarter(q)
	return r
}

func confirmAll(r *Register) {
	for _, p := range Params {
		r.Settings.Confirmed[p.Key] = r.Settings.Value(p.Key)
	}
}
