package zerorate

import (
	"fmt"
	"sort"
	"time"
)

// Checklist annexes of RMC No. 37-2025.
const (
	ChecklistA11      = "A.1.1"
	ChecklistA12      = "A.1.2"
	ChecklistStraddle = "straddles"
)

// ClaimSale is one export sale placed in the quarter, with its verdict.
type ClaimSale struct {
	Sale    Sale    `json:"sale"`
	Finding Finding `json:"finding"`
}

// Claim is the worked-out refund claim for one taxable quarter. Every amount
// is in centavos. Blocked lists what must be typed before any amount means
// anything; when it is not empty the amounts are left at zero and must not be
// shown as an answer.
type Claim struct {
	QuarterStart string   `json:"quarterStart"`
	QuarterEnd   string   `json:"quarterEnd"`
	Today        string   `json:"today"`
	Blocked      []string `json:"blocked"`
	Draft        []string `json:"draft"`
	Warnings     []string `json:"warnings"`

	Sales          []ClaimSale `json:"sales"`
	Purchases      []Purchase  `json:"purchases"`
	PurchaseFlags  []string    `json:"purchaseFlags"`
	CountComplete  int         `json:"countComplete"`
	CountOther     int         `json:"countOther"`
	UnplacedSales  []string    `json:"unplacedSales"`
	OtherQuarterIn []string    `json:"otherQuarterIn"`

	DeclaredZR      Minor `json:"declaredZeroRatedCentavos"` // the export sales entered for the quarter
	ReturnZR        Minor `json:"returnZeroRatedCentavos"`   // zero-rated sales on the VAT return: A in the computation
	SubstantiatedZR Minor `json:"substantiatedZeroRatedCentavos"`
	TaxableSales    Minor `json:"taxableSalesCentavos"`
	ExemptSales     Minor `json:"exemptSalesCentavos"`
	TotalSales      Minor `json:"totalSalesCentavos"`
	OutputVAT       Minor `json:"outputVatCentavos"`

	InputDirectZR      Minor `json:"inputDirectZeroRatedCentavos"`
	InputDirectTaxable Minor `json:"inputDirectTaxableCentavos"`
	InputDirectExempt  Minor `json:"inputDirectExemptCentavos"`
	InputCommon        Minor `json:"inputCommonCentavos"`
	InputTotal         Minor `json:"inputTotalCentavos"`

	CommonToZR     Minor `json:"commonToZeroRatedCentavos"`
	CommonToExempt Minor `json:"commonToExemptCentavos"`
	// AttributableDeclared is the input VAT attributable to all the zero-rated
	// sales in the quarter, as if every one were proved.
	AttributableDeclared Minor `json:"attributableDeclaredCentavos"`
	// DirectSubstantiated and CommonSubstantiated are the parts attributable
	// to the proved sales only.
	DirectSubstantiated  Minor  `json:"directSubstantiatedCentavos"`
	CommonSubstantiated  Minor  `json:"commonSubstantiatedCentavos"`
	AttributableProved   Minor  `json:"attributableProvedCentavos"`
	AtRisk               Minor  `json:"atRiskCentavos"`
	Creditable           Minor  `json:"creditableCentavos"`
	ExcessOverOutput     Minor  `json:"excessOverOutputCentavos"`
	OutputVATExceedsCred bool   `json:"outputVatExceedsCreditable"`
	Claimable            Minor  `json:"claimableCentavos"`
	CapApplied           bool   `json:"capApplied"`
	ZeroReason           string `json:"zeroReason"`

	Checklist      string  `json:"checklist"`
	ChecklistNote  string  `json:"checklistNote"`
	Deadline       string  `json:"deadline"`
	DaysLeft       int     `json:"daysLeft"`
	Expired        bool    `json:"expired"`
	DecisionDays   int     `json:"decisionDays"`
	ReconsiderDays int     `json:"reconsiderDays"`
	AppealDays     int     `json:"appealDays"`
	Quarter        Quarter `json:"quarter"`
}

func inRange(date string, start, end time.Time) bool {
	t := mustDate(date)
	return !t.IsZero() && !t.Before(start) && !t.After(end)
}

// ComputeClaim works out the claim for the taxable quarter ending on end, as
// of today.
//
// The method, which the interface prints beside the figures:
//   - Zero-rated sales are the peso amounts of the export sales invoiced in
//     the quarter. Only bundles that are complete and tie are "proved".
//   - Input VAT directly and entirely for zero-rated sales is attributed to
//     them; common input VAT is allocated "proportionately on the basis of the
//     volume of sales" (Sec. 112(A)), using all sales of the quarter.
//   - The proved figure scales the attributable input VAT by proved over
//     declared zero-rated sales: input VAT for a sale that cannot be proved
//     is treated as not refundable. This is this tool's working method.
//   - Sec. 112(A) refunds input VAT only "to the extent that such input tax
//     has not been applied against output tax". The tool assumes this
//     quarter's output VAT is set against this quarter's creditable input VAT
//     first, and caps the claim at what is left. Input VAT carried over from
//     earlier quarters is not counted. This is also this tool's method.
//   - Each division rounds half up to the centavo, once.
func ComputeClaim(r *Register, end string, today time.Time) (Claim, error) {
	start, last, err := QuarterBounds(end)
	if err != nil {
		return Claim{}, err
	}
	c := Claim{
		QuarterStart: start.Format(ISO), QuarterEnd: last.Format(ISO), Today: today.Format(ISO),
		Blocked: []string{}, Draft: []string{}, Warnings: []string{},
		Sales: []ClaimSale{}, Purchases: []Purchase{}, PurchaseFlags: []string{},
		UnplacedSales: []string{}, OtherQuarterIn: []string{},
	}
	s := r.Settings

	// ---- deadline and checklist, which need nothing typed ----
	years := s.intValue(ParamClaimYears)
	deadline := last.AddDate(years, 0, 0)
	if deadline.Day() != last.Day() {
		// A quarter closing on 29 February has no twin date: take the last day of February, not 1 March.
		deadline = deadline.AddDate(0, 0, -deadline.Day())
	}
	c.Deadline = deadline.Format(ISO)
	c.DaysLeft = int(deadline.Sub(today).Hours() / 24)
	c.Expired = today.After(deadline)
	c.DecisionDays = s.intValue(ParamDecisionDays)
	c.ReconsiderDays = s.intValue(ParamReconsiderDays)
	c.AppealDays = s.intValue(ParamAppealDays)
	switchDay := mustDate(s.Value(ParamChecklistStart))
	switch {
	case !start.Before(switchDay):
		c.Checklist = ChecklistA12
		c.ChecklistNote = "Taxable period from " + switchDay.Format(ISO) + ": the export documents (bills of lading or air waybills, inward-remittance proofs) go to the DTI Export Marketing Bureau, and its certification of the export sales goes to the BIR in their place."
	case last.Before(switchDay):
		c.Checklist = ChecklistA11
		c.ChecklistNote = "Taxable period before " + switchDay.Format(ISO) + ": the export documents go to the BIR with the claim."
	default:
		c.Checklist = ChecklistStraddle
		c.ChecklistNote = "This quarter runs across " + switchDay.Format(ISO) + ", the day the checklist changes. The tool cannot tell which checklist the BIR will apply: ask the processing office before filing."
		c.Draft = append(c.Draft, "The quarter straddles the checklist change on "+switchDay.Format(ISO)+".")
	}
	if c.Expired {
		c.Draft = append(c.Draft, fmt.Sprintf("The %d-year period after the close of the quarter ended on %s. RMC 37-2025: a late claim is received but the processing office recommends outright denial.", years, c.Deadline))
	} else if c.DaysLeft <= 90 {
		c.Warnings = append(c.Warnings, fmt.Sprintf("Only %d days are left to file: the period ends on %s.", c.DaysLeft, c.Deadline))
	}
	if last.After(today) {
		c.Draft = append(c.Draft, "The quarter has not closed yet: sales and purchases can still be added to it.")
	}
	for _, label := range s.Unconfirmed() {
		c.Draft = append(c.Draft, "Not confirmed against the current rule: "+label+".")
	}

	q, _ := r.QuarterFor(c.QuarterEnd)
	c.Quarter = q
	if c.Checklist == ChecklistA12 && q.EMBCert == "" {
		c.Draft = append(c.Draft, "No DTI Export Marketing Bureau certification reference is recorded for this quarter (needed under checklist A.1.2).")
	}

	// ---- export sales in the quarter ----
	findings := CheckAll(r.Sales)
	for _, sale := range r.Sales {
		if sale.Invoice.Date == "" {
			c.UnplacedSales = append(c.UnplacedSales, sale.ID)
			continue
		}
		if !inRange(sale.Invoice.Date, start, last) {
			continue
		}
		f := *findings[sale.ID]
		c.Sales = append(c.Sales, ClaimSale{Sale: sale, Finding: f})
		c.DeclaredZR += sale.Invoice.AmountPHP
		if f.Checked() {
			c.SubstantiatedZR += sale.Invoice.AmountPHP
			c.CountComplete++
		} else {
			c.CountOther++
		}
	}
	sort.Slice(c.Sales, func(i, j int) bool {
		a, b := c.Sales[i].Sale.Invoice, c.Sales[j].Sale.Invoice
		if a.Date != b.Date {
			return a.Date < b.Date
		}
		return Key(a.Number) < Key(b.Number)
	})
	if len(c.UnplacedSales) > 0 {
		c.Warnings = append(c.Warnings, fmt.Sprintf("%d export sale(s) have no invoice date, so they are in no quarter: %v.", len(c.UnplacedSales), c.UnplacedSales))
	}
	if c.CountOther > 0 {
		c.Warnings = append(c.Warnings, fmt.Sprintf("%d of %d export sales in this quarter are not fully substantiated and are left out of the proved figure.", c.CountOther, len(c.Sales)))
	}
	for _, sale := range c.Sales {
		if sale.Sale.Invoice.AmountPHP == 0 {
			c.Blocked = append(c.Blocked, "Export sale "+sale.Sale.ID+" has no peso amount, so the quarter's zero-rated sales cannot be added up.")
		}
	}

	// ---- purchases in the quarter ----
	rate := s.intValue(ParamVATRate)
	for _, p := range r.Purchases {
		if !inRange(p.Date, start, last) {
			continue
		}
		c.Purchases = append(c.Purchases, p)
		switch p.Attribution {
		case AttrZeroRated:
			c.InputDirectZR += p.VATPHP
		case AttrTaxable:
			c.InputDirectTaxable += p.VATPHP
		case AttrExempt:
			c.InputDirectExempt += p.VATPHP
		case AttrCommon:
			c.InputCommon += p.VATPHP
		}
		c.InputTotal += p.VATPHP
		if p.VATPHP > 0 {
			want := Share(p.NetPHP, Minor(rate), 100)
			if absDiff(want, p.VATPHP) > 100 {
				c.PurchaseFlags = append(c.PurchaseFlags, fmt.Sprintf("Purchase %s (%s, invoice %s): VAT PHP %s is not %d%% of the net PHP %s (PHP %s). Check the invoice.",
					p.ID, p.Supplier, p.Invoice, p.VATPHP, rate, p.NetPHP, want))
			}
		}
	}
	sort.Slice(c.Purchases, func(i, j int) bool { return c.Purchases[i].Date < c.Purchases[j].Date })
	c.Blocked = append(c.Blocked, duplicatePurchases(r.Purchases, start, last)...)

	// ---- what must be typed before anything is worked out ----
	if len(c.Sales) == 0 {
		c.Blocked = append(c.Blocked, "No export sale is invoiced in this quarter. There is nothing to attribute input VAT to — that is not the same as a claim of zero.")
	}
	if q.ZeroRatedSales == nil {
		c.Blocked = append(c.Blocked, "Type the quarter's zero-rated sales from the quarterly VAT return. The export sales entered here are checked against it, and it is what splits the common input VAT.")
	} else if c.DeclaredZR > *q.ZeroRatedSales {
		c.Blocked = append(c.Blocked, fmt.Sprintf("The export sales entered for this quarter total PHP %s, more than the PHP %s of zero-rated sales on the VAT return. A sale may be in the wrong quarter or entered twice, or the return figure is mistyped.", c.DeclaredZR, *q.ZeroRatedSales))
	} else if gap := *q.ZeroRatedSales - c.DeclaredZR; gap > 0 {
		c.Warnings = append(c.Warnings, fmt.Sprintf("PHP %s of the zero-rated sales on the VAT return has no export sale entered here. It still counts in total sales and as not substantiated. Enter every export sale of the quarter, even one whose papers are missing.", gap))
	}
	if q.TaxableSales == nil {
		c.Blocked = append(c.Blocked, "Type the quarter's 12% (taxable) sales from the quarterly VAT return — 0 if there were none.")
	}
	if q.ExemptSales == nil {
		c.Blocked = append(c.Blocked, "Type the quarter's VAT-exempt sales — 0 if there were none.")
	}
	if q.OutputVAT == nil {
		c.Blocked = append(c.Blocked, "Type the quarter's output VAT from the quarterly VAT return — 0 if there was none.")
	}
	if len(c.Purchases) == 0 {
		c.Blocked = append(c.Blocked, "No purchase with input VAT is dated in this quarter. Add the purchase invoices: there is no input VAT to refund without them.")
	}
	if len(c.Blocked) > 0 {
		return c, nil
	}

	c.ReturnZR = *q.ZeroRatedSales
	c.TaxableSales = *q.TaxableSales
	c.ExemptSales = *q.ExemptSales
	c.OutputVAT = *q.OutputVAT
	c.TotalSales = c.ReturnZR + c.TaxableSales + c.ExemptSales

	c.CommonToZR = Share(c.InputCommon, c.ReturnZR, c.TotalSales)
	c.CommonToExempt = Share(c.InputCommon, c.ExemptSales, c.TotalSales)
	c.AttributableDeclared = c.InputDirectZR + c.CommonToZR
	c.DirectSubstantiated = Share(c.InputDirectZR, c.SubstantiatedZR, c.ReturnZR)
	c.CommonSubstantiated = Share(c.InputCommon, c.SubstantiatedZR, c.TotalSales)
	c.AttributableProved = c.DirectSubstantiated + c.CommonSubstantiated
	c.AtRisk = c.AttributableDeclared - c.AttributableProved

	c.Creditable = c.InputTotal - c.InputDirectExempt - c.CommonToExempt
	if c.Creditable > c.OutputVAT {
		c.ExcessOverOutput = c.Creditable - c.OutputVAT
	} else {
		c.OutputVATExceedsCred = true
	}
	c.Claimable = c.AttributableProved
	if c.ExcessOverOutput < c.Claimable {
		c.Claimable = c.ExcessOverOutput
		c.CapApplied = true
	}

	switch {
	case c.Claimable > 0:
	case c.SubstantiatedZR == 0:
		c.ZeroReason = "None of this quarter's export sales is fully substantiated, so no input VAT is attributed to a proved zero-rated sale. Complete the bundles first."
	case c.OutputVATExceedsCred:
		c.ZeroReason = fmt.Sprintf("Output VAT (PHP %s) uses up all the creditable input VAT (PHP %s), so nothing is left that has not been applied against output tax.", c.OutputVAT, c.Creditable)
	case c.AttributableProved == 0:
		c.ZeroReason = "No input VAT is directly for export sales and the common input VAT allocated to them rounds to nothing."
	}
	if c.AtRisk > 0 {
		c.Warnings = append(c.Warnings, fmt.Sprintf("PHP %s of input VAT is attributable to export sales that are not yet substantiated. Completing those bundles would bring it into the claim.", c.AtRisk))
	}
	return c, nil
}

// duplicatePurchases names a purchase invoice entered more than once, matched
// on the invoice number and the supplier (its TIN, or its name), with case,
// spaces and punctuation ignored. Counting one invoice twice doubles its input
// VAT, so the claim is blocked until the extra entry is deleted.
func duplicatePurchases(ps []Purchase, start, end time.Time) []string {
	groups := map[string][]Purchase{}
	var order []string
	add := func(k string, p Purchase) {
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], p)
	}
	for _, p := range ps {
		add("name|"+Key(p.Invoice)+"|"+Key(p.Supplier), p)
		if Key(p.SupplierTIN) != "" {
			add("tin|"+Key(p.Invoice)+"|"+Key(p.SupplierTIN), p)
		}
	}
	var out []string
	named := map[string]bool{}
	for _, k := range order {
		g := groups[k]
		if len(g) < 2 {
			continue
		}
		var ids []string
		here := false
		for _, p := range g {
			ids = append(ids, p.ID)
			here = here || inRange(p.Date, start, end)
		}
		if !here || named[fmt.Sprint(ids)] {
			continue
		}
		named[fmt.Sprint(ids)] = true
		out = append(out, fmt.Sprintf("Purchase invoice %q from %s is entered more than once (purchases %v): its input VAT would be counted twice. Delete the extra entry.", g[0].Invoice, g[0].Supplier, ids))
	}
	return out
}
