package zerorate

import (
	"strings"
	"testing"
)

func findingFor(t *testing.T, r *Register, id string) Finding {
	t.Helper()
	f := CheckAll(r.Sales)[id]
	if f == nil {
		t.Fatalf("no finding for %s", id)
	}
	return *f
}

func hasText(xs []string, sub string) bool {
	for _, x := range xs {
		if strings.Contains(x, sub) {
			return true
		}
	}
	return false
}

func TestCompleteBundleReconciles(t *testing.T) {
	r := New()
	id := mustSale(t, r, fullSale())
	f := findingFor(t, r, id)
	if f.Status != StatusComplete {
		t.Fatalf("status %s, missing %v, problems %v", f.Status, f.Missing, f.Problems)
	}
	if f.RemittedFC != 1000000 {
		t.Errorf("remitted %d", f.RemittedFC)
	}
	// 565,000.00 × 9,980/10,000 = 563,870.00 booked; credited 568,860.00; gain 4,990.00.
	if f.ForexDiff == nil || *f.ForexDiff != 499000 {
		t.Errorf("forex diff %v", f.ForexDiff)
	}
}

func TestMissingRemittanceIsIncompleteNotComplete(t *testing.T) {
	r := New()
	id := mustSale(t, r, partSale())
	f := findingFor(t, r, id)
	if f.Status != StatusIncomplete || !hasText(f.Missing, "inward remittance") {
		t.Fatalf("status %s missing %v", f.Status, f.Missing)
	}
}

func TestShortRemittanceDoesNotReconcile(t *testing.T) {
	in := fullSale()
	in.Remittances[0].AllocatedFC = "9,000.00"
	in.Remittances[0].CreditFC = "9,000.00"
	r := New()
	f := findingFor(t, r, mustSale(t, r, in))
	if f.Status != StatusMismatch || !hasText(f.Problems, "not shown as received") {
		t.Fatalf("status %s problems %v", f.Status, f.Problems)
	}
}

func TestUnexplainedDeclarationDifferenceDoesNotReconcile(t *testing.T) {
	in := fullSale()
	in.Declaration.ExplainedFC = ""
	in.Declaration.ExplainedReason = ""
	r := New()
	f := findingFor(t, r, mustSale(t, r, in))
	if f.Status != StatusMismatch || !hasText(f.Problems, "does not equal the invoice") {
		t.Fatalf("problems %v", f.Problems)
	}
	// An explanation of the wrong size is not an explanation.
	in.Declaration.ExplainedFC = "400.00"
	in.Declaration.ExplainedReason = "freight"
	r = New()
	f = findingFor(t, r, mustSale(t, r, in))
	if f.Status != StatusMismatch {
		t.Fatalf("a USD 400 explanation of a USD 500 gap was accepted")
	}
}

func TestPesoAmountMustMatchRate(t *testing.T) {
	in := fullSale()
	in.Invoice.AmountPHP = "565,100.00"
	r := New()
	f := findingFor(t, r, mustSale(t, r, in))
	if f.Status != StatusMismatch || !hasText(f.Problems, "off by PHP 100.00") {
		t.Fatalf("problems %v", f.Problems)
	}
	// One centavo is a rounding difference, accepted with a note.
	in.Invoice.AmountPHP = "565,000.01"
	r = New()
	f = findingFor(t, r, mustSale(t, r, in))
	if f.Status != StatusComplete || !hasText(f.Notes, "rounding") {
		t.Fatalf("status %s notes %v", f.Status, f.Notes)
	}
}

func TestPesoComputedFromRateIsSaidSo(t *testing.T) {
	in := partSale()
	s, err := BuildSale(in, testToday)
	if err != nil {
		t.Fatal(err)
	}
	if s.Invoice.AmountPHP != 34200000 || !s.Invoice.PHPComputed {
		t.Fatalf("PHP %d computed %v", s.Invoice.AmountPHP, s.Invoice.PHPComputed)
	}
}

func TestOfficialReceiptAndPesoProceedsFail(t *testing.T) {
	in := fullSale()
	in.Invoice.Title = "official-receipt"
	in.Remittances[0].Currency = "PHP"
	r := New()
	f := findingFor(t, r, mustSale(t, r, in))
	if f.Status != StatusMismatch || !hasText(f.Problems, "Official Receipt") || !hasText(f.Problems, "arrived in pesos") {
		t.Fatalf("problems %v", f.Problems)
	}
}

func TestOneInvoiceEnteredTwiceIsCaughtWhateverTheSpelling(t *testing.T) {
	r := New()
	a := mustSale(t, r, fullSale())
	in := fullSale()
	in.Invoice.Number = "inv 0101" // same invoice typed differently
	in.Remittances[0].Ref = "TT-0002"
	in.Declaration.Number = "ED-X"
	b := mustSale(t, r, in)
	all := CheckAll(r.Sales)
	for _, id := range []string{a, b} {
		f := all[id]
		if f.Status != StatusMismatch || !hasText(f.Problems, "also entered as export sale") {
			t.Fatalf("%s: %v", id, f.Problems)
		}
		if !hasText(f.Notes, `"INV-0101" and "inv 0101"`) {
			t.Errorf("%s: look-alike not shown: %v", id, f.Notes)
		}
	}
}

func TestOneBankCreditCannotPayMoreThanItBroughtIn(t *testing.T) {
	r := New()
	a := mustSale(t, r, fullSale())
	in := partSale()
	in.Invoice.AmountFC = "6,000.00"
	in.Remittances = []RemittanceInput{{Bank: "Example Bank", Ref: "tt 0001", Date: "2025-05-30", Currency: "USD",
		CreditFC: "9,980.00", AllocatedFC: "6,000.00"}}
	b := mustSale(t, r, in)
	all := CheckAll(r.Sales)
	for _, id := range []string{a, b} {
		if f := all[id]; f.Status != StatusMismatch || !hasText(f.Problems, "cannot pay more than it brought in") {
			t.Fatalf("%s: %s %v", id, f.Status, f.Problems)
		}
	}
}

func TestOneBankCreditSplitCorrectlyIsAccepted(t *testing.T) {
	r := New()
	one := fullSale()
	one.Remittances[0].CreditFC = "15,980.00"
	a := mustSale(t, r, one)
	in := partSale()
	in.Remittances = []RemittanceInput{{Bank: "Example Bank", Ref: "TT-0001", Date: "2025-05-30", Currency: "USD",
		CreditFC: "15,980.00", AllocatedFC: "6,000.00"}}
	b := mustSale(t, r, in)
	all := CheckAll(r.Sales)
	for _, id := range []string{a, b} {
		if f := all[id]; f.Status != StatusComplete {
			t.Fatalf("%s: %s %v %v", id, f.Status, f.Missing, f.Problems)
		}
	}
}

func TestSharedDeclarationComparedWithAllItsInvoices(t *testing.T) {
	r := New()
	one := fullSale()
	one.Declaration = DeclarationInput{Number: "ED-SHARED", Date: "2025-04-16", Currency: "USD", ValueFC: "16,000.00"}
	two := partSale()
	two.Declaration = DeclarationInput{Number: "ED-SHARED", Date: "2025-04-16", Currency: "USD", ValueFC: "16,000.00"}
	two.Remittances = []RemittanceInput{{Bank: "Example Bank", Ref: "TT-9", Date: "2025-06-01", Currency: "USD", CreditFC: "6,000.00", AllocatedFC: "6,000.00"}}
	a, b := mustSale(t, r, one), mustSale(t, r, two)
	all := CheckAll(r.Sales)
	if all[a].Status != StatusComplete || all[b].Status != StatusComplete {
		t.Fatalf("%v / %v", all[a].Problems, all[b].Problems)
	}
	// The same declaration with a different value on one sale is a conflict.
	r.Sales[1].Declaration.ValueFC = 1500000
	all = CheckAll(r.Sales)
	if all[a].Status != StatusMismatch || !hasText(all[a].Problems, "different values") {
		t.Fatalf("%v", all[a].Problems)
	}
}

func TestBuildSaleRefusesBadInput(t *testing.T) {
	bad := []func(*SaleInput){
		func(s *SaleInput) { s.Invoice.AmountFC = "10,00" },
		func(s *SaleInput) { s.Invoice.Date = "2025-02-30" },
		func(s *SaleInput) { s.Invoice.Date = "2027-01-01" }, // after today
		func(s *SaleInput) { s.Invoice.Currency = "US$" },
		func(s *SaleInput) { s.Invoice.Title = "" },
		func(s *SaleInput) { s.Transport.Kind = "" },
		func(s *SaleInput) { s.Remittances[0].PesoCredited = "1,2" },
	}
	for i, f := range bad {
		in := fullSale()
		f(&in)
		if _, err := BuildSale(in, testToday); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
}
