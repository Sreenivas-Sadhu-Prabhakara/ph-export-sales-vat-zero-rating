package zerorate

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Register is everything the tool keeps: who is claiming, one evidence bundle
// per export sale, the purchases that carry input VAT, the figures typed per
// quarter, and the operator's statutory settings. It is a working file for
// assembling a claim, not a statutory register: it records references to
// documents that were issued elsewhere and issues none itself.
type Register struct {
	Claimant  Claimant   `json:"claimant"`
	Settings  Settings   `json:"settings"`
	Sales     []Sale     `json:"sales"`
	Purchases []Purchase `json:"purchases"`
	Quarters  []Quarter  `json:"quarters"`
	NextID    int        `json:"nextId"`
}

// Claimant is the exporter.
type Claimant struct {
	Name    string `json:"name"`
	TIN     string `json:"tin"`
	RDO     string `json:"rdo"`
	Address string `json:"address"`
	// Size is the taxpayer size under RA 11976: micro, small, medium or large.
	Size string `json:"size"`
}

// TaxpayerSizes are the four sizes RA 11976 sets, by yearly gross sales.
var TaxpayerSizes = map[string]string{
	"":       "Not stated",
	"micro":  "Micro (gross sales below PHP 3M)",
	"small":  "Small (PHP 3M to below 20M)",
	"medium": "Medium (PHP 20M to below 1B)",
	"large":  "Large (PHP 1B and up)",
}

// Sale is the evidence bundle for one export sale of goods.
type Sale struct {
	ID          string       `json:"id"`
	Invoice     Invoice      `json:"invoice"`
	Declaration Declaration  `json:"declaration"`
	Transport   Transport    `json:"transport"`
	Remittances []Remittance `json:"remittances"`
	Notes       string       `json:"notes"`
	UpdatedAt   string       `json:"updatedAt"`
}

// Invoice is the zero-rated sales invoice. Amounts are hundredths of the
// invoice currency and centavos.
type Invoice struct {
	Number   string `json:"number"`
	Date     string `json:"date"`
	Title    string `json:"title"` // "invoice" or "official-receipt", as printed on the document
	Buyer    string `json:"buyer"`
	Country  string `json:"country"`
	Currency string `json:"currency"`
	AmountFC Minor  `json:"amountFcHundredths"`
	Rate     Rate   `json:"rateMicroPesoPerUnit"`
	// AmountPHP is the peso amount recorded for the sale, in centavos.
	AmountPHP Minor `json:"amountCentavos"`
	// PHPComputed is true when the peso amount was worked out here from the
	// rate rather than typed from the invoice.
	PHPComputed bool `json:"phpComputed"`
}

// Declaration is the Bureau of Customs export declaration.
type Declaration struct {
	Number   string `json:"number"`
	Date     string `json:"date"`
	Currency string `json:"currency"`
	ValueFC  Minor  `json:"valueFcHundredths"`
	// ExplainedFC is a difference from the invoice the owner can account for
	// (freight and insurance on a CIF invoice against an FOB declaration),
	// with the reason. It is not a tolerance: it must equal the difference.
	ExplainedFC     Minor  `json:"explainedFcHundredths"`
	ExplainedReason string `json:"explainedReason"`
}

// Transport is the bill of lading or air waybill.
type Transport struct {
	Kind   string `json:"kind"` // "bl" or "awb"
	Number string `json:"number"`
	Date   string `json:"date"` // shipped on board / flight date
}

// Remittance is one bank credit of inward foreign-currency proceeds, or the
// part of one that pays this invoice.
type Remittance struct {
	Bank     string `json:"bank"`
	Ref      string `json:"ref"`
	Date     string `json:"date"`
	Currency string `json:"currency"`
	// CreditFC is the whole bank credit; AllocatedFC is the part of it that
	// pays this invoice. One credit that pays three invoices is entered on all
	// three with the same reference, and the tool checks the parts add up.
	CreditFC    Minor `json:"creditFcHundredths"`
	AllocatedFC Minor `json:"allocatedFcHundredths"`
	// ChargesFC are bank charges taken out of this invoice's proceeds before
	// they arrived, which is why a full payment can arrive short.
	ChargesFC Minor `json:"chargesFcHundredths"`
	// PesoCredited is the peso amount the bank credited for this part, in
	// centavos, or nil when the proceeds were kept in a foreign-currency account.
	PesoCredited *Minor `json:"pesoCreditedCentavos,omitempty"`
}

// Attribution says which sales a purchase's input VAT serves.
const (
	AttrZeroRated = "zero-rated"
	AttrTaxable   = "taxable"
	AttrExempt    = "exempt"
	AttrCommon    = "common"
)

// Attributions lists them with the wording the interface uses.
var Attributions = map[string]string{
	AttrZeroRated: "Directly and entirely for export (zero-rated) sales",
	AttrTaxable:   "Directly and entirely for 12% local sales",
	AttrExempt:    "Directly and entirely for VAT-exempt sales",
	AttrCommon:    "Common: cannot be traced to one kind of sale",
}

// Purchase is one purchase invoice carrying input VAT, in centavos.
type Purchase struct {
	ID          string `json:"id"`
	Supplier    string `json:"supplier"`
	SupplierTIN string `json:"supplierTin"`
	Invoice     string `json:"invoice"`
	Date        string `json:"date"`
	NetPHP      Minor  `json:"netCentavos"`
	VATPHP      Minor  `json:"vatCentavos"`
	Attribution string `json:"attribution"`
	Notes       string `json:"notes"`
	UpdatedAt   string `json:"updatedAt"`
}

// Quarter holds what the owner types for one taxable quarter from the
// quarterly VAT return. A nil figure has not been typed, which is different
// from zero, and the claim will not be worked out until it is.
type Quarter struct {
	End string `json:"end"`
	// ZeroRatedSales is the return's figure. The export sales entered here
	// are checked against it, and it is what splits the common input VAT, so
	// a sale left out of the bundles cannot shrink total sales.
	ZeroRatedSales *Minor `json:"zeroRatedSalesCentavos,omitempty"`
	TaxableSales   *Minor `json:"taxableSalesCentavos,omitempty"`
	ExemptSales    *Minor `json:"exemptSalesCentavos,omitempty"`
	OutputVAT      *Minor `json:"outputVatCentavos,omitempty"`
	EMBCert        string `json:"embCertification"`
	Notes          string `json:"notes"`
}

// New returns an empty register.
func New() *Register {
	r := &Register{}
	r.Normalise()
	return r
}

// Normalise fills the nil maps and slices a JSON file may leave out.
func (r *Register) Normalise() {
	if r.Settings.Values == nil {
		r.Settings.Values = map[string]string{}
	}
	if r.Settings.Confirmed == nil {
		r.Settings.Confirmed = map[string]string{}
	}
	if r.Sales == nil {
		r.Sales = []Sale{}
	}
	if r.Purchases == nil {
		r.Purchases = []Purchase{}
	}
	if r.Quarters == nil {
		r.Quarters = []Quarter{}
	}
	for i := range r.Sales {
		if r.Sales[i].Remittances == nil {
			r.Sales[i].Remittances = []Remittance{}
		}
	}
}

// ---------- dates ----------

// ISO is the only date format read or written.
const ISO = "2006-01-02"

// ParseDate reads YYYY-MM-DD and refuses a day that is not in its month. An
// empty string is the zero time with no error: "not recorded yet".
func ParseDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	t, err := time.ParseInLocation(ISO, raw, time.UTC)
	if err != nil || t.Format(ISO) != raw {
		return time.Time{}, fmt.Errorf("%q is not a real date in YYYY-MM-DD form", raw)
	}
	return t, nil
}

func mustDate(raw string) time.Time { t, _ := ParseDate(raw); return t }

// Today is the calendar day on this machine, taken when asked.
func Today() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// ---------- normalising references ----------

var notAlnum = regexp.MustCompile(`[^A-Z0-9]`)

// Key reduces a typed reference to letters and digits, upper case, so that
// "BL-2025/001", "bl 2025 001" and "BL2025001" are recognised as one document.
func Key(raw string) string {
	return notAlnum.ReplaceAllString(strings.ToUpper(raw), "")
}

// ---------- inputs from the form ----------

// SaleInput is a bundle as the form sends it: every amount a string, so the
// server, not the browser, decides what a typed number means.
type SaleInput struct {
	ID          string            `json:"id"`
	Invoice     InvoiceInput      `json:"invoice"`
	Declaration DeclarationInput  `json:"declaration"`
	Transport   Transport         `json:"transport"`
	Remittances []RemittanceInput `json:"remittances"`
	Notes       string            `json:"notes"`
}

// InvoiceInput is the invoice part of the form.
type InvoiceInput struct {
	Number, Date, Title, Buyer, Country, Currency, AmountFC, Rate, AmountPHP string
}

// DeclarationInput is the export declaration part of the form.
type DeclarationInput struct {
	Number, Date, Currency, ValueFC, ExplainedFC, ExplainedReason string
}

// RemittanceInput is one remittance line of the form.
type RemittanceInput struct {
	Bank, Ref, Date, Currency, CreditFC, AllocatedFC, ChargesFC, PesoCredited string
}

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

func optAmount(label, raw string) (Minor, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	v, err := ParseAmount(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", label, err)
	}
	return v, nil
}

func optDate(label, raw string, today time.Time) (string, error) {
	t, err := ParseDate(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", label, err)
	}
	if t.IsZero() {
		return "", nil
	}
	if t.After(today) {
		return "", fmt.Errorf("%s: %s is after today (%s); a document cannot be dated in the future", label, raw, today.Format(ISO))
	}
	return t.Format(ISO), nil
}

func optCurrency(label, raw string) (string, error) {
	c := strings.ToUpper(strings.TrimSpace(raw))
	if c == "" || currencyCode.MatchString(c) {
		return c, nil
	}
	return "", fmt.Errorf("%s: %q is not a three-letter currency code such as USD", label, raw)
}

// BuildSale turns the form into a bundle. A wrongly typed field is an error
// and nothing is saved; a field left blank is allowed, because documents
// arrive one at a time, and shows up as missing when the bundle is checked.
func BuildSale(in SaleInput, today time.Time) (Sale, error) {
	var s Sale
	var err error
	s.ID = strings.TrimSpace(in.ID)
	s.Notes = strings.TrimSpace(in.Notes)

	iv := in.Invoice
	s.Invoice.Number = strings.TrimSpace(iv.Number)
	s.Invoice.Buyer = strings.TrimSpace(iv.Buyer)
	s.Invoice.Country = strings.TrimSpace(iv.Country)
	switch iv.Title {
	case "invoice", "official-receipt":
		s.Invoice.Title = iv.Title
	default:
		return s, fmt.Errorf("invoice: say whether the document is titled Invoice or Official Receipt")
	}
	if s.Invoice.Date, err = optDate("invoice date", iv.Date, today); err != nil {
		return s, err
	}
	if s.Invoice.Currency, err = optCurrency("invoice currency", iv.Currency); err != nil {
		return s, err
	}
	if s.Invoice.AmountFC, err = optAmount("invoice amount in its currency", iv.AmountFC); err != nil {
		return s, err
	}
	if strings.TrimSpace(iv.Rate) != "" {
		if s.Invoice.Rate, err = ParseRate(iv.Rate); err != nil {
			return s, fmt.Errorf("invoice exchange rate: %w", err)
		}
	}
	if s.Invoice.AmountPHP, err = optAmount("invoice amount in pesos", iv.AmountPHP); err != nil {
		return s, err
	}
	if strings.TrimSpace(iv.AmountPHP) == "" && s.Invoice.Rate > 0 && s.Invoice.AmountFC > 0 {
		s.Invoice.AmountPHP = ToPeso(s.Invoice.AmountFC, s.Invoice.Rate)
		s.Invoice.PHPComputed = true
	}

	d := in.Declaration
	s.Declaration.Number = strings.TrimSpace(d.Number)
	s.Declaration.ExplainedReason = strings.TrimSpace(d.ExplainedReason)
	if s.Declaration.Date, err = optDate("export declaration date", d.Date, today); err != nil {
		return s, err
	}
	if s.Declaration.Currency, err = optCurrency("export declaration currency", d.Currency); err != nil {
		return s, err
	}
	if s.Declaration.ValueFC, err = optAmount("export declaration value", d.ValueFC); err != nil {
		return s, err
	}
	if s.Declaration.ExplainedFC, err = optAmount("explained difference", d.ExplainedFC); err != nil {
		return s, err
	}

	t := in.Transport
	switch t.Kind {
	case "bl", "awb":
		s.Transport.Kind = t.Kind
	default:
		return s, fmt.Errorf("transport document: choose bill of lading or air waybill")
	}
	s.Transport.Number = strings.TrimSpace(t.Number)
	if s.Transport.Date, err = optDate("shipment date", t.Date, today); err != nil {
		return s, err
	}

	s.Remittances = []Remittance{}
	for i, ri := range in.Remittances {
		label := "remittance " + strconv.Itoa(i+1)
		if strings.TrimSpace(ri.Bank+ri.Ref+ri.Date+ri.CreditFC+ri.AllocatedFC+ri.ChargesFC+ri.PesoCredited) == "" {
			continue // an untouched blank line
		}
		var rm Remittance
		rm.Bank = strings.TrimSpace(ri.Bank)
		rm.Ref = strings.TrimSpace(ri.Ref)
		if rm.Date, err = optDate(label+" date", ri.Date, today); err != nil {
			return s, err
		}
		if rm.Currency, err = optCurrency(label+" currency", ri.Currency); err != nil {
			return s, err
		}
		if rm.CreditFC, err = optAmount(label+" whole credit", ri.CreditFC); err != nil {
			return s, err
		}
		if rm.AllocatedFC, err = optAmount(label+" part for this invoice", ri.AllocatedFC); err != nil {
			return s, err
		}
		if rm.ChargesFC, err = optAmount(label+" bank charges", ri.ChargesFC); err != nil {
			return s, err
		}
		if strings.TrimSpace(ri.PesoCredited) != "" {
			v, err := ParseAmount(ri.PesoCredited)
			if err != nil {
				return s, fmt.Errorf("%s pesos credited: %w", label, err)
			}
			rm.PesoCredited = &v
		}
		s.Remittances = append(s.Remittances, rm)
	}
	return s, nil
}

// PurchaseInput is a purchase as the form sends it.
type PurchaseInput struct {
	ID, Supplier, SupplierTIN, Invoice, Date, NetPHP, VATPHP, Attribution, Notes string
}

// BuildPurchase checks and converts a purchase. Every field the computation
// needs is required: a purchase without its VAT amount cannot be counted.
func BuildPurchase(in PurchaseInput, today time.Time) (Purchase, error) {
	p := Purchase{
		ID: strings.TrimSpace(in.ID), Supplier: strings.TrimSpace(in.Supplier),
		SupplierTIN: strings.TrimSpace(in.SupplierTIN), Invoice: strings.TrimSpace(in.Invoice),
		Notes: strings.TrimSpace(in.Notes),
	}
	if p.Supplier == "" || p.Invoice == "" {
		return p, fmt.Errorf("a purchase needs the supplier and the supplier's invoice number")
	}
	if strings.TrimSpace(in.Date) == "" {
		return p, fmt.Errorf("a purchase needs its invoice date: it decides the quarter")
	}
	var err error
	if p.Date, err = optDate("purchase date", in.Date, today); err != nil {
		return p, err
	}
	if p.NetPHP, err = ParseAmount(in.NetPHP); err != nil {
		return p, fmt.Errorf("net amount: %w", err)
	}
	if p.VATPHP, err = ParseAmount(in.VATPHP); err != nil {
		return p, fmt.Errorf("input VAT: %w", err)
	}
	if _, ok := Attributions[in.Attribution]; !ok {
		return p, fmt.Errorf("choose which sales this purchase serves")
	}
	p.Attribution = in.Attribution
	return p, nil
}

// QuarterInput is the quarter form.
type QuarterInput struct {
	End, ZeroRatedSales, TaxableSales, ExemptSales, OutputVAT, EMBCert, Notes string
}

// QuarterBounds returns the first and last day of the taxable quarter that
// ends on end. end must be the last day of a month; a fiscal-year quarter
// ending in any month is allowed.
func QuarterBounds(end string) (time.Time, time.Time, error) {
	t, err := ParseDate(end)
	if err != nil || t.IsZero() {
		return time.Time{}, time.Time{}, fmt.Errorf("%q is not the last day of a quarter in YYYY-MM-DD form", end)
	}
	if t.AddDate(0, 0, 1).Day() != 1 {
		return time.Time{}, time.Time{}, fmt.Errorf("%s is not the last day of a month: a taxable quarter ends on a month end", end)
	}
	start := time.Date(t.Year(), t.Month()-2, 1, 0, 0, 0, 0, time.UTC)
	return start, t, nil
}

// BuildQuarter checks and converts the quarter form. A blank figure stays
// nil — not typed — rather than becoming zero.
func BuildQuarter(in QuarterInput) (Quarter, error) {
	q := Quarter{EMBCert: strings.TrimSpace(in.EMBCert), Notes: strings.TrimSpace(in.Notes)}
	if _, end, err := QuarterBounds(in.End); err != nil {
		return q, err
	} else {
		q.End = end.Format(ISO)
	}
	opt := func(label, raw string) (*Minor, error) {
		if strings.TrimSpace(raw) == "" {
			return nil, nil
		}
		v, err := ParseAmount(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", label, err)
		}
		return &v, nil
	}
	var err error
	if q.ZeroRatedSales, err = opt("zero-rated sales", in.ZeroRatedSales); err != nil {
		return q, err
	}
	if q.TaxableSales, err = opt("12% sales", in.TaxableSales); err != nil {
		return q, err
	}
	if q.ExemptSales, err = opt("exempt sales", in.ExemptSales); err != nil {
		return q, err
	}
	if q.OutputVAT, err = opt("output VAT", in.OutputVAT); err != nil {
		return q, err
	}
	return q, nil
}

// QuarterFor returns the stored figures for the quarter ending on end.
func (r *Register) QuarterFor(end string) (Quarter, bool) {
	for _, q := range r.Quarters {
		if q.End == end {
			return q, true
		}
	}
	return Quarter{End: end}, false
}

// PutQuarter stores the figures for a quarter, replacing earlier ones.
func (r *Register) PutQuarter(q Quarter) {
	for i := range r.Quarters {
		if r.Quarters[i].End == q.End {
			r.Quarters[i] = q
			return
		}
	}
	r.Quarters = append(r.Quarters, q)
}

func (r *Register) newID(prefix string) string {
	r.NextID++
	return prefix + strconv.Itoa(r.NextID)
}

// PutSale adds a bundle, or replaces the one with the same id.
func (r *Register) PutSale(s Sale, now time.Time) (string, error) {
	s.UpdatedAt = now.Format(time.RFC3339)
	if s.ID == "" {
		s.ID = r.newID("S")
		r.Sales = append(r.Sales, s)
		return s.ID, nil
	}
	for i := range r.Sales {
		if r.Sales[i].ID == s.ID {
			r.Sales[i] = s
			return s.ID, nil
		}
	}
	return "", fmt.Errorf("there is no export sale %q to change", s.ID)
}

// DeleteSale removes a bundle.
func (r *Register) DeleteSale(id string) error {
	for i := range r.Sales {
		if r.Sales[i].ID == id {
			r.Sales = append(r.Sales[:i], r.Sales[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("there is no export sale %q", id)
}

// PutPurchase adds a purchase, or replaces the one with the same id.
func (r *Register) PutPurchase(p Purchase, now time.Time) (string, error) {
	p.UpdatedAt = now.Format(time.RFC3339)
	if p.ID == "" {
		p.ID = r.newID("P")
		r.Purchases = append(r.Purchases, p)
		return p.ID, nil
	}
	for i := range r.Purchases {
		if r.Purchases[i].ID == p.ID {
			r.Purchases[i] = p
			return p.ID, nil
		}
	}
	return "", fmt.Errorf("there is no purchase %q to change", p.ID)
}

// DeletePurchase removes a purchase.
func (r *Register) DeletePurchase(id string) error {
	for i := range r.Purchases {
		if r.Purchases[i].ID == id {
			r.Purchases = append(r.Purchases[:i], r.Purchases[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("there is no purchase %q", id)
}
