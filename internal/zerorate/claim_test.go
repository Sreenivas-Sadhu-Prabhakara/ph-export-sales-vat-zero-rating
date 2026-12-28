package zerorate

import (
	"strings"
	"testing"
)

func TestWorkedExampleMatchesHandCalculation(t *testing.T) {
	r := example(t)
	confirmAll(r)
	c, err := ComputeClaim(r, "2025-06-30", testToday)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Blocked) != 0 {
		t.Fatalf("blocked: %v", c.Blocked)
	}
	// Worked by hand in the docs page, centavos.
	want := map[string][2]Minor{
		"declared ZR":     {c.DeclaredZR, 90700000},
		"proved ZR":       {c.SubstantiatedZR, 56500000},
		"total sales":     {c.TotalSales, 120000000},
		"input total":     {c.InputTotal, 9120000},
		"J common to ZR":  {c.CommonToZR, 1814000},
		"K attributable":  {c.AttributableDeclared, 7814000},
		"L direct proved": {c.DirectSubstantiated, 3737596},
		"M common proved": {c.CommonSubstantiated, 1130000},
		"N proved":        {c.AttributableProved, 4867596},
		"O at risk":       {c.AtRisk, 2946404},
		"P to exempt":     {c.CommonToExempt, 186000},
		"Q creditable":    {c.Creditable, 8814000},
		"S excess":        {c.ExcessOverOutput, 6414000},
		"T claimable":     {c.Claimable, 4867596},
	}
	for name, v := range want {
		if v[0] != v[1] {
			t.Errorf("%s = %s, want %s", name, v[0], v[1])
		}
	}
	if c.CapApplied {
		t.Error("cap applied when output VAT leaves enough")
	}
	if c.Checklist != ChecklistA12 || c.Deadline != "2027-06-30" || c.Expired {
		t.Errorf("checklist %s deadline %s expired %v", c.Checklist, c.Deadline, c.Expired)
	}
	if len(c.Draft) != 0 {
		t.Errorf("draft reasons on a confirmed, complete claim: %v", c.Draft)
	}
	if len(c.Purchases) != 4 {
		t.Errorf("purchase from 1 July counted in the June quarter: %d", len(c.Purchases))
	}
}

func TestOutputVATCapsTheClaim(t *testing.T) {
	r := example(t)
	r.Quarters[0].OutputVAT = m(5000000) // PHP 50,000.00
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	// Q 88,140.00 − R 50,000.00 = 38,140.00 < N 48,675.96.
	if c.Claimable != 3814000 || !c.CapApplied {
		t.Fatalf("claimable %s cap %v", c.Claimable, c.CapApplied)
	}
	r.Quarters[0].OutputVAT = m(9000000)
	c, _ = ComputeClaim(r, "2025-06-30", testToday)
	if c.Claimable != 0 || !strings.Contains(c.ZeroReason, "uses up") {
		t.Fatalf("claimable %s reason %q", c.Claimable, c.ZeroReason)
	}
}

func TestBlankFiguresBlockRatherThanCountAsZero(t *testing.T) {
	r := example(t)
	r.Quarters[0].ExemptSales = nil
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	if len(c.Blocked) == 0 || c.Claimable != 0 || c.AttributableProved != 0 {
		t.Fatalf("a blank exempt-sales figure was treated as zero: %+v", c.Blocked)
	}
	// A quarter with no export sale says so; it does not report a claim of nil as an answer.
	c, _ = ComputeClaim(r, "2025-12-31", testToday)
	if !hasText(c.Blocked, "No export sale") {
		t.Fatalf("empty quarter not blocked: %v", c.Blocked)
	}
}

func TestNothingSubstantiatedGivesNilWithTheReason(t *testing.T) {
	r := example(t)
	r.Sales[0].Remittances = []Remittance{}
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	if c.SubstantiatedZR != 0 || c.Claimable != 0 || !strings.Contains(c.ZeroReason, "None of this quarter") {
		t.Fatalf("proved %s claim %s reason %q", c.SubstantiatedZR, c.Claimable, c.ZeroReason)
	}
	if c.AtRisk != c.AttributableDeclared {
		t.Errorf("at risk %s, attributable %s", c.AtRisk, c.AttributableDeclared)
	}
}

func TestDeadlineAndChecklistByPeriod(t *testing.T) {
	r := New()
	cases := []struct {
		end, deadline, checklist string
		expired                  bool
	}{
		{"2025-03-31", "2027-03-31", ChecklistA11, false},
		{"2025-06-30", "2027-06-30", ChecklistA12, false},
		{"2024-12-31", "2026-12-31", ChecklistA11, false},      // two days left on 29 Dec 2026
		{"2024-09-30", "2026-09-30", ChecklistA11, true},       // passed
		{"2025-05-31", "2027-05-31", ChecklistStraddle, false}, // fiscal quarter March–May 2025
	}
	for _, tc := range cases {
		c, err := ComputeClaim(r, tc.end, testToday)
		if err != nil {
			t.Fatal(err)
		}
		if c.Deadline != tc.deadline || c.Checklist != tc.checklist || c.Expired != tc.expired {
			t.Errorf("%s: deadline %s checklist %s expired %v", tc.end, c.Deadline, c.Checklist, c.Expired)
		}
	}
	c, _ := ComputeClaim(r, "2024-12-31", testToday)
	if c.DaysLeft != 2 || !hasText(c.Warnings, "Only 2 days") {
		t.Errorf("days left %d warnings %v", c.DaysLeft, c.Warnings)
	}
	c, _ = ComputeClaim(r, "2024-09-30", testToday)
	if !hasText(c.Draft, "outright denial") {
		t.Errorf("expired claim not stamped: %v", c.Draft)
	}
	c, _ = ComputeClaim(r, "2025-05-31", testToday)
	if !hasText(c.Draft, "straddles") {
		t.Errorf("straddle not stamped: %v", c.Draft)
	}
	if _, err := ComputeClaim(r, "2025-06-29", testToday); err == nil {
		t.Error("a quarter ending mid-month was accepted")
	}
}

func TestChangedFigureWithdrawsConfirmation(t *testing.T) {
	r := example(t)
	confirmAll(r)
	r.Settings.Values[ParamClaimYears] = "3"
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	if !hasText(c.Draft, "Not confirmed") || c.Deadline != "2028-06-30" {
		t.Fatalf("draft %v deadline %s", c.Draft, c.Deadline)
	}
	if len(r.Settings.Unconfirmed()) != 1 {
		t.Errorf("unconfirmed %v", r.Settings.Unconfirmed())
	}
	if err := ValidateParam(ParamClaimYears, "two"); err == nil {
		t.Error("a non-number accepted")
	}
	if err := ValidateParam(ParamChecklistStart, "2025-04-31"); err == nil {
		t.Error("an impossible date accepted")
	}
}

func TestA12NeedsTheEMBCertification(t *testing.T) {
	r := example(t)
	confirmAll(r)
	r.Quarters[0].EMBCert = ""
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	if !hasText(c.Draft, "Export Marketing Bureau") {
		t.Fatalf("draft %v", c.Draft)
	}
}

func TestPurchaseVATThatIsNotTheRateIsFlagged(t *testing.T) {
	r := example(t)
	mustPurchase(t, r, PurchaseInput{Supplier: "Typo", Invoice: "T-1", Date: "2025-06-03", NetPHP: "10,000.00", VATPHP: "12,000.00", Attribution: AttrCommon})
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	if !hasText(c.PurchaseFlags, "Typo") {
		t.Fatalf("flags %v", c.PurchaseFlags)
	}
}

func TestOrderOfEntryDoesNotChangeTheClaim(t *testing.T) {
	a := example(t)
	b := example(t)
	b.Sales[0], b.Sales[1] = b.Sales[1], b.Sales[0]
	b.Purchases[0], b.Purchases[3] = b.Purchases[3], b.Purchases[0]
	ca, _ := ComputeClaim(a, "2025-06-30", testToday)
	cb, _ := ComputeClaim(b, "2025-06-30", testToday)
	if ca.Claimable != cb.Claimable || ca.AttributableProved != cb.AttributableProved {
		t.Fatalf("%s vs %s", ca.Claimable, cb.Claimable)
	}
}
