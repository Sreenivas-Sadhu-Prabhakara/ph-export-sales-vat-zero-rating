package zerorate

import (
	"fmt"
	"sort"
	"strings"
)

// Status of one bundle.
const (
	StatusComplete   = "complete"   // every document is in and every amount ties
	StatusIncomplete = "incomplete" // nothing contradicts, but a document or figure is missing
	StatusMismatch   = "mismatch"   // something on the documents does not agree
)

// Finding is the verdict on one bundle. Only a complete bundle is counted as
// a substantiated zero-rated sale.
type Finding struct {
	SaleID   string   `json:"saleId"`
	Status   string   `json:"status"`
	Missing  []string `json:"missing"`
	Problems []string `json:"problems"`
	Notes    []string `json:"notes"`
	// RemittedFC is what the remittances say arrived for this invoice,
	// including charges taken on the way.
	RemittedFC Minor `json:"remittedFcHundredths"`
	// PesoCredited is the sum of the peso credits recorded, and ForexDiff the
	// credits less the invoice peso amount for the converted part. Both are
	// nil when no part was converted. A forex difference is reported, not
	// treated as a mismatch: the rate on the remittance day is not the rate
	// on the invoice day.
	PesoCredited *Minor `json:"pesoCreditedCentavos,omitempty"`
	ForexDiff    *int64 `json:"forexDiffCentavos,omitempty"`
}

// Checked reports whether a bundle counts as substantiated.
func (f Finding) Checked() bool { return f.Status == StatusComplete }

func absDiff(a, b Minor) Minor {
	if a > b {
		return a - b
	}
	return b - a
}

// CheckAll judges every bundle, alone and against each other, and returns the
// findings keyed by sale id.
func CheckAll(sales []Sale) map[string]*Finding {
	out := map[string]*Finding{}
	for _, s := range sales {
		f := checkOne(s)
		out[s.ID] = &f
	}
	crossCheck(sales, out)
	for _, f := range out {
		switch {
		case len(f.Problems) > 0:
			f.Status = StatusMismatch
		case len(f.Missing) > 0:
			f.Status = StatusIncomplete
		default:
			f.Status = StatusComplete
		}
		if f.Missing == nil {
			f.Missing = []string{}
		}
		if f.Problems == nil {
			f.Problems = []string{}
		}
		if f.Notes == nil {
			f.Notes = []string{}
		}
	}
	return out
}

func checkOne(s Sale) Finding {
	f := Finding{SaleID: s.ID}
	miss := func(what string) { f.Missing = append(f.Missing, what) }
	bad := func(format string, a ...any) { f.Problems = append(f.Problems, fmt.Sprintf(format, a...)) }
	note := func(format string, a ...any) { f.Notes = append(f.Notes, fmt.Sprintf(format, a...)) }

	iv := s.Invoice
	cur := iv.Currency

	// ---- the invoice ----
	if iv.Number == "" {
		miss("invoice number")
	}
	if iv.Date == "" {
		miss("invoice date")
	}
	if iv.Buyer == "" {
		miss("foreign buyer on the invoice")
	}
	if cur == "" {
		miss("invoice currency")
	}
	if iv.AmountFC == 0 {
		miss("invoice amount in its currency")
	}
	if iv.AmountPHP == 0 {
		miss("invoice amount in pesos (or the exchange rate to work it out)")
	}
	if iv.Title == "official-receipt" {
		bad("The sales document is titled Official Receipt. Under RA 11976 the invoice is the document that supports a sale; an official receipt does not.")
	}
	if cur == "PHP" {
		bad("The invoice is in pesos. Sec. 112(A) needs the proceeds in acceptable foreign currency, accounted for under BSP rules.")
	}
	if iv.Rate > 0 && iv.AmountFC > 0 && iv.AmountPHP > 0 && !iv.PHPComputed {
		want := ToPeso(iv.AmountFC, iv.Rate)
		if d := absDiff(want, iv.AmountPHP); d > 1 {
			bad("The invoice peso amount PHP %s is not %s × %s = PHP %s (off by PHP %s).",
				iv.AmountPHP, iv.AmountFC, iv.Rate, want, d)
		} else if d == 1 {
			note("The invoice peso amount differs by one centavo from %s × %s rounded half up: a rounding difference, accepted.", iv.AmountFC, iv.Rate)
		}
	}
	if iv.Rate == 0 && iv.AmountPHP > 0 {
		note("No exchange rate recorded, so the peso amount on the invoice could not be checked against the foreign amount.")
	}
	if iv.PHPComputed {
		note("The peso amount PHP %s was worked out here from %s × %s, rounded half up to the centavo. Check it against the invoice.", iv.AmountPHP, iv.AmountFC, iv.Rate)
	}

	// ---- the export declaration ----
	d := s.Declaration
	if d.Number == "" {
		miss("export declaration number")
	}
	if d.Date == "" {
		miss("export declaration date")
	}
	if d.ValueFC == 0 {
		miss("value on the export declaration")
	}
	if d.Currency != "" && cur != "" && d.Currency != cur {
		bad("The export declaration is in %s and the invoice in %s.", d.Currency, cur)
	}
	if d.ExplainedFC > 0 && d.ExplainedReason == "" {
		bad("A difference of %s is entered as explained but no reason is given.", d.ExplainedFC)
	}
	// The value comparison itself is made in crossCheck, because one
	// declaration may cover several invoices.

	// ---- the bill of lading or air waybill ----
	t := s.Transport
	name := "bill of lading"
	if t.Kind == "awb" {
		name = "air waybill"
	}
	if t.Number == "" {
		miss(name + " number")
	}
	if t.Date == "" {
		miss(name + " shipment date")
	}
	if t.Date != "" && iv.Date != "" {
		if gap := int(mustDate(t.Date).Sub(mustDate(iv.Date)).Hours() / 24); gap > 60 || gap < -60 {
			note("The %s is dated %d days from the invoice. Be ready to show the shipment belongs to this sale.", name, gap)
		}
	}

	// ---- the remittances ----
	if len(s.Remittances) == 0 {
		miss("proof of inward remittance (bank credit advice or certificate)")
	}
	var paid Minor
	var peso Minor
	var pesoFC Minor
	converted := false
	for i, rm := range s.Remittances {
		n := i + 1
		if rm.Ref == "" {
			miss(fmt.Sprintf("reference of remittance %d", n))
		}
		if rm.Bank == "" {
			miss(fmt.Sprintf("bank of remittance %d", n))
		}
		if rm.Date == "" {
			miss(fmt.Sprintf("date of remittance %d", n))
		}
		if rm.AllocatedFC == 0 {
			miss(fmt.Sprintf("amount of remittance %d that pays this invoice", n))
		}
		if rm.Currency == "PHP" {
			bad("Remittance %d arrived in pesos. Sec. 112(A) needs the proceeds in acceptable foreign currency.", n)
		} else if rm.Currency != "" && cur != "" && rm.Currency != cur {
			bad("Remittance %d is in %s and the invoice in %s.", n, rm.Currency, cur)
		}
		if rm.CreditFC > 0 && rm.AllocatedFC > rm.CreditFC {
			bad("Remittance %d puts %s towards this invoice, more than the whole credit of %s.", n, rm.AllocatedFC, rm.CreditFC)
		}
		if rm.CreditFC == 0 && rm.AllocatedFC > 0 {
			miss(fmt.Sprintf("whole amount of the bank credit for remittance %d", n))
		}
		if rm.Date != "" && iv.Date != "" && rm.Date < iv.Date {
			note("Remittance %d is dated before the invoice: an advance payment. Keep the contract that shows it pays this sale.", n)
		}
		paid += rm.AllocatedFC + rm.ChargesFC
		if rm.PesoCredited != nil {
			converted = true
			peso += *rm.PesoCredited
			pesoFC += rm.AllocatedFC
		}
	}
	f.RemittedFC = paid
	if len(s.Remittances) > 0 && iv.AmountFC > 0 {
		switch {
		case paid < iv.AmountFC:
			bad("Remittances account for %s %s of the invoice's %s %s: %s %s is not shown as received. An unremitted export sale is not substantiated.",
				cur, paid, cur, iv.AmountFC, cur, iv.AmountFC-paid)
		case paid > iv.AmountFC:
			bad("Remittances put %s %s towards an invoice of %s %s, %s too much. Check the parts allocated to each invoice.",
				cur, paid, cur, iv.AmountFC, paid-iv.AmountFC)
		}
	}
	if converted {
		f.PesoCredited = &peso
		if iv.AmountFC > 0 && iv.AmountPHP > 0 {
			// The invoice peso amount for the part that was converted.
			booked := Share(iv.AmountPHP, pesoFC, iv.AmountFC)
			diff := int64(peso) - int64(booked)
			f.ForexDiff = &diff
		}
	}
	return f
}

type group struct {
	raw   map[string]string // sale id → reference as typed
	sales []string
}

func addTo(m map[string]*group, key, raw, id string) {
	if key == "" {
		return
	}
	g := m[key]
	if g == nil {
		g = &group{raw: map[string]string{}}
		m[key] = g
	}
	if _, seen := g.raw[id]; !seen {
		g.sales = append(g.sales, id)
	}
	g.raw[id] = raw
}

func typedDifferently(g *group) []string {
	set := map[string]bool{}
	for _, r := range g.raw {
		set[r] = true
	}
	if len(set) < 2 {
		return nil
	}
	var out []string
	for r := range set {
		out = append(out, fmt.Sprintf("%q", r))
	}
	sort.Strings(out)
	return out
}

func others(g *group, id string) string {
	var out []string
	for _, s := range g.sales {
		if s != id {
			out = append(out, s)
		}
	}
	return strings.Join(out, ", ")
}

// crossCheck looks across bundles: the same invoice entered twice, one
// declaration shared by several invoices, one bank credit spread over several
// invoices. References are matched with case, spaces and punctuation removed.
func crossCheck(sales []Sale, out map[string]*Finding) {
	byID := map[string]Sale{}
	invoices := map[string]*group{}
	decls := map[string]*group{}
	transports := map[string]*group{}
	remits := map[string]*group{}
	for _, s := range sales {
		byID[s.ID] = s
		addTo(invoices, Key(s.Invoice.Number), s.Invoice.Number, s.ID)
		addTo(decls, Key(s.Declaration.Number), s.Declaration.Number, s.ID)
		addTo(transports, Key(s.Transport.Number), s.Transport.Number, s.ID)
		for _, rm := range s.Remittances {
			addTo(remits, Key(rm.Ref), rm.Ref, s.ID)
		}
	}

	for _, g := range invoices {
		if len(g.sales) < 2 {
			continue
		}
		for _, id := range g.sales {
			out[id].Problems = append(out[id].Problems, fmt.Sprintf(
				"Invoice number %q is also entered as export sale %s. One invoice is one sale; counting it twice overstates zero-rated sales.",
				g.raw[id], others(g, id)))
		}
	}

	for _, g := range transports {
		if len(g.sales) < 2 {
			continue
		}
		for _, id := range g.sales {
			out[id].Notes = append(out[id].Notes, fmt.Sprintf(
				"The same transport document %q is on export sale %s. A consolidated shipment is normal; make sure it lists both invoices.",
				g.raw[id], others(g, id)))
		}
	}

	// Declarations: one declaration may cover several invoices; compare its
	// value with all of them together.
	for _, g := range decls {
		var invTotal, explained Minor
		values := map[Minor]bool{}
		var value Minor
		cur := ""
		for _, id := range g.sales {
			s := byID[id]
			invTotal += s.Invoice.AmountFC
			explained += s.Declaration.ExplainedFC
			if s.Declaration.ValueFC > 0 {
				values[s.Declaration.ValueFC] = true
				value = s.Declaration.ValueFC
			}
			cur = s.Invoice.Currency
		}
		ids := g.sales
		problem := func(msg string) {
			for _, id := range ids {
				out[id].Problems = append(out[id].Problems, msg)
			}
		}
		if len(values) > 1 {
			problem(fmt.Sprintf("Export declaration %q is entered with different values on sales %s.", g.raw[ids[0]], strings.Join(ids, ", ")))
			continue
		}
		if value == 0 || invTotal == 0 {
			continue
		}
		if len(ids) > 1 {
			for _, id := range ids {
				out[id].Notes = append(out[id].Notes, fmt.Sprintf(
					"Export declaration %q covers export sales %s; its value is compared with their invoices together.",
					g.raw[id], strings.Join(ids, ", ")))
			}
		}
		gap := absDiff(invTotal, value)
		switch {
		case gap == 0 && explained == 0:
		case gap == explained:
			for _, id := range ids {
				out[id].Notes = append(out[id].Notes, fmt.Sprintf(
					"Invoice and declaration differ by %s %s, explained: %s", cur, gap, byID[id].Declaration.ExplainedReason))
			}
		case explained == 0:
			problem(fmt.Sprintf("The export declaration value %s %s does not equal the invoice amount %s %s (difference %s). If it is freight and insurance on a CIF invoice, enter it as an explained difference with the reason.",
				cur, value, cur, invTotal, gap))
		default:
			problem(fmt.Sprintf("The invoice and declaration differ by %s %s, but %s is entered as explained.", cur, gap, explained))
		}
	}

	// Remittances: the parts of one bank credit must not add up to more than
	// the credit, and every entry of it must agree on the whole.
	for key, g := range remits {
		var allocated Minor
		banks := map[string]string{}
		credits := map[Minor]bool{}
		var credit Minor
		dates := map[string]bool{}
		for _, id := range g.sales {
			for _, rm := range byID[id].Remittances {
				if Key(rm.Ref) != key {
					continue
				}
				if rm.Bank != "" {
					banks[Key(rm.Bank)] = rm.Bank
				}
				allocated += rm.AllocatedFC
				if rm.CreditFC > 0 {
					credits[rm.CreditFC] = true
					credit = rm.CreditFC
				}
				if rm.Date != "" {
					dates[rm.Date] = true
				}
			}
		}
		problem := func(msg string) {
			for _, id := range g.sales {
				out[id].Problems = append(out[id].Problems, msg)
			}
		}
		ref := g.raw[g.sales[0]]
		if len(credits) > 1 {
			problem(fmt.Sprintf("Bank credit %q is entered with different whole amounts on sales %s.", ref, strings.Join(g.sales, ", ")))
		} else if credit > 0 && allocated > credit {
			problem(fmt.Sprintf("Bank credit %q is %s but %s of it is counted towards invoices (sales %s). One credit cannot pay more than it brought in.",
				ref, credit, allocated, strings.Join(g.sales, ", ")))
		}
		if len(dates) > 1 {
			problem(fmt.Sprintf("Bank credit %q is entered with different dates on sales %s.", ref, strings.Join(g.sales, ", ")))
		}
		if len(banks) > 1 {
			problem(fmt.Sprintf("Bank credit reference %q is entered under different banks. If it is one credit, type the bank the same way each time; if they are two credits, put the bank's code in front of each reference so they cannot be taken for one.", ref))
		}
		if len(g.sales) > 1 {
			for _, id := range g.sales {
				out[id].Notes = append(out[id].Notes, fmt.Sprintf("Bank credit %q is shared with export sale %s.", g.raw[id], others(g, id)))
			}
		}
	}

	// Look-alikes: one reference typed two ways is matched as one, and said so.
	for _, m := range []map[string]*group{invoices, decls, transports, remits} {
		for _, g := range m {
			if forms := typedDifferently(g); forms != nil {
				for _, id := range g.sales {
					out[id].Notes = append(out[id].Notes, fmt.Sprintf(
						"%s are treated as one reference (case, spaces and punctuation ignored).", strings.Join(forms, " and ")))
				}
			}
		}
	}
}
