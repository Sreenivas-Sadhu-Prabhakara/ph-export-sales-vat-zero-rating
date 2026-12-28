package zerorate

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// This file is the ONLY place the refund packet's layout is defined: its
// sections, their columns and their order. The interface and the CSV files
// draw whatever this file returns.
//
// The layout is this tool's own working layout. It is not BIR Form No. 1914,
// not the BIR's or the DTI Export Marketing Bureau's prescribed schedule, and
// not an electronic invoice. It is a working paper for assembling a claim.

// LayoutNotice is printed at the top of every packet and every CSV file.
const LayoutNotice = "Working paper prepared with an Open MSME tool. This layout is the tool's own: it is not BIR Form No. 1914 (Application for VAT Credit/Refund Claims), not the schedule or template the BIR or the DTI Export Marketing Bureau prescribes, and not a BIR electronic invoice. Check every figure and the current prescribed forms before filing."

// Section is one part of the packet.
type Section struct {
	ID      string     `json:"id"`
	Heading string     `json:"heading"`
	Note    string     `json:"note"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Total   []string   `json:"total,omitempty"`
}

// Packet is the whole refund packet for one quarter.
type Packet struct {
	Title    string      `json:"title"`
	Draft    bool        `json:"draft"`
	Stamp    string      `json:"stamp"`
	Notice   string      `json:"notice"`
	Reasons  []string    `json:"reasons"`
	Header   [][2]string `json:"header"`
	Sections []Section   `json:"sections"`
	Claim    Claim       `json:"claim"`
}

func fcOrBlank(m Minor) string {
	if m == 0 {
		return ""
	}
	return m.String()
}

func orMissing(s string) string {
	if strings.TrimSpace(s) == "" {
		return "MISSING"
	}
	return s
}

// BuildPacket lays out the claim. A claim that is blocked still gives a
// packet, stamped NOT READY, so the owner can see what is missing; it never
// carries a refund figure.
func BuildPacket(r *Register, c Claim) Packet {
	p := Packet{
		Title:  "Input VAT refund packet, Sec. 112(A) — taxable quarter " + c.QuarterStart + " to " + c.QuarterEnd,
		Notice: LayoutNotice,
	}
	p.Reasons = append(p.Reasons, c.Blocked...)
	p.Reasons = append(p.Reasons, c.Draft...)
	switch {
	case len(c.Blocked) > 0:
		p.Draft, p.Stamp = true, "NOT READY — NO REFUND FIGURE"
	case len(c.Draft) > 0:
		p.Draft, p.Stamp = true, "DRAFT"
	default:
		p.Stamp = "WORKING COPY — CHECK BEFORE FILING"
	}
	cl := r.Claimant
	size := TaxpayerSizes[cl.Size]
	p.Header = [][2]string{
		{"Claimant", orMissing(cl.Name)},
		{"TIN", orMissing(cl.TIN)},
		{"RDO", cl.RDO},
		{"Registered address", cl.Address},
		{"Taxpayer size (RA 11976)", size},
		{"Taxable quarter", c.QuarterStart + " to " + c.QuarterEnd},
		{"Checklist of requirements (RMC 37-2025)", checklistLabel(c.Checklist)},
		{"Last day to file (Sec. 112(A))", c.Deadline + daysLeftText(c)},
		{"DTI-EMB certification reference", c.Quarter.EMBCert},
		{"Prepared on", c.Today},
	}
	p.Claim = c

	p.Sections = append(p.Sections, salesSchedule(c), purchaseSchedule(c))
	if len(c.Blocked) == 0 {
		p.Sections = append(p.Sections, computation(c))
	}
	p.Sections = append(p.Sections, bundles(c)...)
	return p
}

func checklistLabel(c string) string {
	switch c {
	case ChecklistA11:
		return "Annex A.1.1 (taxable periods before 1 April 2025)"
	case ChecklistA12:
		return "Annex A.1.2 (taxable periods from 1 April 2025)"
	default:
		return "UNRESOLVED: the quarter straddles the change of checklist"
	}
}

func daysLeftText(c Claim) string {
	if c.Expired {
		return " (PASSED)"
	}
	return fmt.Sprintf(" (%d days from %s)", c.DaysLeft, c.Today)
}

func statusLabel(s string) string {
	switch s {
	case StatusComplete:
		return "Substantiated"
	case StatusIncomplete:
		return "Incomplete — not counted"
	default:
		return "Does not reconcile — not counted"
	}
}

// salesSchedule is Schedule 1, the substantiation schedule of zero-rated sales.
func salesSchedule(c Claim) Section {
	s := Section{
		ID:      "sales",
		Heading: "Schedule 1 — Zero-rated export sales and their evidence",
		Note:    "One row per export sale invoiced in the quarter. Only rows marked Substantiated are counted in the proved figure. Foreign amounts are in the invoice currency; peso amounts in PHP.",
		Columns: []string{"No.", "Invoice no.", "Invoice date", "Buyer", "Country", "Currency", "Invoice amount", "Rate (PHP per unit)", "Invoice PHP",
			"Export declaration no.", "Declaration date", "BL/AWB no.", "Shipped", "Remittance ref(s)", "Remittance date(s)", "Remitted incl. charges", "PHP credited", "Status", "Missing or not agreeing"},
		Rows: [][]string{},
	}
	for i, cs := range c.Sales {
		sale, f := cs.Sale, cs.Finding
		var refs, dates []string
		for _, rm := range sale.Remittances {
			refs = append(refs, strings.TrimSpace(rm.Bank+" "+rm.Ref))
			dates = append(dates, rm.Date)
		}
		credited := ""
		if f.PesoCredited != nil {
			credited = f.PesoCredited.String()
		}
		rate := ""
		if sale.Invoice.Rate > 0 {
			rate = sale.Invoice.Rate.String()
		}
		transport := sale.Transport.Number
		if transport != "" {
			transport = strings.ToUpper(sale.Transport.Kind) + ": " + transport
		}
		why := append(append([]string{}, prefixAll("missing: ", f.Missing)...), f.Problems...)
		s.Rows = append(s.Rows, []string{
			strconv.Itoa(i + 1), sale.Invoice.Number, sale.Invoice.Date, sale.Invoice.Buyer, sale.Invoice.Country, sale.Invoice.Currency,
			fcOrBlank(sale.Invoice.AmountFC), rate, fcOrBlank(sale.Invoice.AmountPHP),
			sale.Declaration.Number, sale.Declaration.Date, transport, sale.Transport.Date,
			strings.Join(refs, "; "), strings.Join(dates, "; "), fcOrBlank(f.RemittedFC), credited,
			statusLabel(f.Status), strings.Join(why, " | "),
		})
	}
	s.Total = []string{"", "", "", "", "", "", "", "Declared PHP", c.DeclaredZR.String(), "", "", "", "", "", "", "", "Proved PHP", c.SubstantiatedZR.String(), ""}
	return s
}

func prefixAll(p string, xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = p + x
	}
	return out
}

// purchaseSchedule is Schedule 2, the input VAT on purchases in the quarter.
func purchaseSchedule(c Claim) Section {
	s := Section{
		ID:      "purchases",
		Heading: "Schedule 2 — Purchases with input VAT in the quarter",
		Note:    "Amounts in PHP. Keep the original purchase invoices: RMC 37-2025 has them stamped \"VAT refund claimed\". Importations need the BOC-RAD VAT Payment Certification, which this tool does not track.",
		Columns: []string{"No.", "Supplier", "Supplier TIN", "Invoice no.", "Date", "Net PHP", "Input VAT PHP", "Serves"},
		Rows:    [][]string{},
	}
	for i, p := range c.Purchases {
		s.Rows = append(s.Rows, []string{strconv.Itoa(i + 1), p.Supplier, p.SupplierTIN, p.Invoice, p.Date, p.NetPHP.String(), p.VATPHP.String(), Attributions[p.Attribution]})
	}
	s.Total = []string{"", "", "", "", "", "Total", c.InputTotal.String(), ""}
	return s
}

// computation is the worked attribution, line by line.
func computation(c Claim) Section {
	row := func(label string, amount Minor, how string) []string { return []string{label, amount.String(), how} }
	s := Section{
		ID:      "computation",
		Heading: "Computation of input VAT attributable to zero-rated sales",
		Note:    "Amounts in PHP. Each division is rounded half up to the centavo once. The proved figure and the output-VAT cap are this tool's working method, explained beside each line: check them against current rules and rulings.",
		Columns: []string{"Line", "PHP", "How"},
	}
	s.Rows = [][]string{
		row("A. Zero-rated sales of the quarter", c.ReturnZR, fmt.Sprintf("typed from the quarterly VAT return; %d export sale(s) entered here, PHP %s", len(c.Sales), c.DeclaredZR)),
		row("B. Zero-rated sales, substantiated", c.SubstantiatedZR, fmt.Sprintf("%d complete bundle(s)", c.CountComplete)),
		row("C. 12% sales", c.TaxableSales, "typed from the quarterly VAT return"),
		row("D. VAT-exempt sales", c.ExemptSales, "typed from the quarterly VAT return"),
		row("E. Total sales", c.TotalSales, "A + C + D"),
		row("F. Input VAT directly for zero-rated sales", c.InputDirectZR, "Schedule 2"),
		row("G. Input VAT directly for 12% sales", c.InputDirectTaxable, "Schedule 2"),
		row("H. Input VAT directly for exempt sales", c.InputDirectExempt, "Schedule 2; not creditable"),
		row("I. Common input VAT", c.InputCommon, "Schedule 2"),
		row("J. Common input VAT allocated to zero-rated sales", c.CommonToZR, "I × A ÷ E (Sec. 112(A): by volume of sales)"),
		row("K. Input VAT attributable to all zero-rated sales", c.AttributableDeclared, "F + J"),
		row("L. Direct input VAT for substantiated sales", c.DirectSubstantiated, "F × B ÷ A (tool's method)"),
		row("M. Common input VAT for substantiated sales", c.CommonSubstantiated, "I × B ÷ E (tool's method)"),
		row("N. Input VAT attributable to substantiated zero-rated sales", c.AttributableProved, "L + M"),
		row("O. Not claimable until the missing evidence is in", c.AtRisk, "K − N"),
		row("P. Common input VAT allocated to exempt sales", c.CommonToExempt, "I × D ÷ E; not creditable"),
		row("Q. Creditable input VAT of the quarter", c.Creditable, "F + G + I − P"),
		row("R. Output VAT of the quarter", c.OutputVAT, "typed from the quarterly VAT return"),
		row("S. Input VAT not applied against output VAT", c.ExcessOverOutput, "Q − R, not below zero (tool's method; excess input VAT carried over from earlier quarters is not counted)"),
	}
	how := "lesser of N and S"
	if c.CapApplied {
		how = "lesser of N and S: S is lower, so output VAT limits the claim"
	}
	s.Total = []string{"T. Amount of the refund claim", c.Claimable.String(), how}
	if c.ZeroReason != "" {
		s.Rows = append(s.Rows, []string{"Why T is nil", "", c.ZeroReason})
	}
	return s
}

// bundles lists what goes to whom, by the checklist for the period. The items
// are drawn from the RMC 37-2025 digest; the annexes themselves were not read.
func bundles(c Claim) []Section {
	proved := 0
	for _, cs := range c.Sales {
		if cs.Finding.Checked() {
			proved++
		}
	}
	exportDocs := [][]string{
		{"Bills of lading / air waybills for the substantiated sales", strconv.Itoa(proved) + " sale(s), Schedule 1"},
		{"Export declarations for the substantiated sales", strconv.Itoa(proved) + " sale(s), Schedule 1"},
		{"Bank certifications or credit advices of inward remittance", strconv.Itoa(proved) + " sale(s), Schedule 1"},
		{"Sales invoices of the export sales", strconv.Itoa(proved) + " sale(s), Schedule 1"},
	}
	bir := [][]string{
		{"BIR Form No. 1914, Application for VAT Credit/Refund Claims, signed by the authorised signatory", "prepare on the BIR form"},
		{"Certified copies of the sales invoices of the zero-rated sales, signed by the president, proprietor or head of finance", strconv.Itoa(proved) + " invoice(s)"},
		{"Certified copies of the purchase invoices supporting the input VAT", strconv.Itoa(len(c.Purchases)) + " purchase(s), Schedule 2"},
		{"Quarterly VAT return showing the deduction of the input VAT claimed, filed on or before the date of application", "RMC 37-2025: a return filed later leads to denial"},
		{"Notarised sworn certification of completeness of documents", "RMC 37-2025 Annex A.1.3.1 / A.1.3.2"},
		{"Notarised secretary's certificate, partnership resolution or SPA for the signatory, with ID", ""},
		{"Schedules 1 and 2 of this packet", "working layout, not the prescribed template"},
	}
	note := "Items drawn from the digest of RMC No. 37-2025; the annex checklists themselves were not read when this tool was built. Tick each against the current annex before filing."
	switch c.Checklist {
	case ChecklistA12:
		bir = append([][]string{{"DTI Export Marketing Bureau certification of the export sales, in place of the bills of lading and bank remittance proofs", orMissing(c.Quarter.EMBCert)}}, bir...)
		return []Section{
			{ID: "emb", Heading: "Bundle for the DTI Export Marketing Bureau (checklist A.1.2)", Note: note, Columns: []string{"Document", "Count / reference"}, Rows: exportDocs},
			{ID: "bir", Heading: "Bundle for the BIR (checklist A.1.2)", Note: note, Columns: []string{"Document", "Count / reference"}, Rows: bir},
		}
	case ChecklistA11:
		return []Section{{ID: "bir", Heading: "Bundle for the BIR (checklist A.1.1)", Note: note, Columns: []string{"Document", "Count / reference"}, Rows: append(bir, exportDocs...)}}
	default:
		return []Section{{ID: "bir", Heading: "Bundle: checklist unresolved", Note: "The quarter straddles the change of checklist. Ask the processing office which annex applies. " + note, Columns: []string{"Document", "Count / reference"}, Rows: append(bir, exportDocs...)}}
	}
}

// WriteCSV writes one section of the packet as CSV, the layout notice and the
// stamp first, so a schedule copied into a spreadsheet keeps its warning.
func WriteCSV(w io.Writer, p Packet, id string) error {
	for _, s := range p.Sections {
		if s.ID != id {
			continue
		}
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{p.Stamp})
		_ = cw.Write([]string{p.Notice})
		_ = cw.Write([]string{p.Title})
		_ = cw.Write([]string{s.Heading})
		_ = cw.Write(s.Columns)
		for _, row := range s.Rows {
			_ = cw.Write(safeCells(row))
		}
		if s.Total != nil {
			_ = cw.Write(safeCells(s.Total))
		}
		cw.Flush()
		return cw.Error()
	}
	return fmt.Errorf("the packet has no section %q", id)
}

// safeCells stops a typed name such as "=HYPERLINK(...)" from running as a
// formula when the CSV is opened in a spreadsheet.
func safeCells(row []string) []string {
	out := make([]string, len(row))
	for i, c := range row {
		if c != "" && strings.ContainsRune("=+-@\t\r", rune(c[0])) {
			c = "'" + c
		}
		out[i] = c
	}
	return out
}
