package zerorate

import (
	"strings"
	"testing"
)

// Review: total sales split the common input VAT. Leaving an unprovable sale
// out of the bundles used to shrink total sales and inflate the claim; the
// return's zero-rated figure now sets the total, so the claim is the same.
func TestLeavingASaleOutDoesNotInflateTheClaim(t *testing.T) {
	with, err := ComputeClaim(example(t), "2025-06-30", testToday)
	if err != nil {
		t.Fatal(err)
	}
	r := New()
	mustSale(t, r, fullSale()) // partSale (PHP 342,000.00, unpaid) not entered
	for _, p := range example(t).Purchases {
		p.ID = ""
		r.PutPurchase(p, testToday)
	}
	q, _ := example(t).QuarterFor("2025-06-30")
	r.PutQuarter(q)
	without, err := ComputeClaim(r, "2025-06-30", testToday)
	if err != nil {
		t.Fatal(err)
	}
	if with.Claimable != 4867596 || without.Claimable != with.Claimable || without.TotalSales != with.TotalSales {
		t.Fatalf("claim with the unpaid sale %s, without it %s (total sales %s vs %s)", with.Claimable, without.Claimable, with.TotalSales, without.TotalSales)
	}
	if !strings.Contains(strings.Join(without.Warnings, " "), "342,000.00 of the zero-rated sales on the VAT return has no export sale") {
		t.Fatalf("no warning about the missing sale: %v", without.Warnings)
	}

	// More export sales entered than the return declares: blocked.
	q.ZeroRatedSales = m(50000000)
	r.PutQuarter(q)
	if c, _ := ComputeClaim(r, "2025-06-30", testToday); len(c.Blocked) == 0 || c.Claimable != 0 {
		t.Fatalf("bundles above the return were not blocked: %v", c.Blocked)
	}
	// Not typed: blocked, not zero.
	q.ZeroRatedSales = nil
	r.PutQuarter(q)
	if c, _ := ComputeClaim(r, "2025-06-30", testToday); len(c.Blocked) == 0 {
		t.Fatal("a blank zero-rated figure did not block the claim")
	}
}

// Review: one purchase invoice entered twice doubled its input VAT.
func TestPurchaseEnteredTwiceBlocksTheClaim(t *testing.T) {
	r := example(t)
	mustPurchase(t, r, PurchaseInput{Supplier: "POWER COMPANY", Invoice: "e 9", Date: "2025-05-11", NetPHP: "200,000.00", VATPHP: "24,000.00", Attribution: AttrCommon})
	c, err := ComputeClaim(r, "2025-06-30", testToday)
	if err != nil {
		t.Fatal(err)
	}
	if c.Claimable != 0 || !strings.Contains(strings.Join(c.Blocked, " "), "entered more than once") {
		t.Fatalf("claim %s, blocked %v", c.Claimable, c.Blocked)
	}
	// Same number from a different supplier is a different invoice.
	r = example(t)
	mustPurchase(t, r, PurchaseInput{Supplier: "Water company", Invoice: "E-9", Date: "2025-05-11", NetPHP: "100.00", VATPHP: "12.00", Attribution: AttrCommon})
	if c, _ := ComputeClaim(r, "2025-06-30", testToday); len(c.Blocked) != 0 {
		t.Fatalf("two suppliers' invoice E-9 blocked the claim: %v", c.Blocked)
	}
}

// Review: a fiscal quarter closing on 29 February 2024 gave 1 March 2026.
func TestDeadlineForAQuarterClosingOn29February(t *testing.T) {
	c, err := ComputeClaim(New(), "2024-02-29", testToday)
	if err != nil {
		t.Fatal(err)
	}
	if c.Deadline != "2026-02-28" || !c.Expired {
		t.Fatalf("deadline %s expired %v", c.Deadline, c.Expired)
	}
	if c, _ := ComputeClaim(New(), "2025-06-30", testToday); c.Deadline != "2027-06-30" {
		t.Fatalf("ordinary quarter deadline %s", c.Deadline)
	}
}
