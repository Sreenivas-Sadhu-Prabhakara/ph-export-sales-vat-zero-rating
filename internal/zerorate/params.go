package zerorate

import (
	"fmt"
	"strconv"
	"strings"
)

// This file is the one place where a statutory figure lives. Every figure the
// computation uses is here, with where it came from and when it was checked,
// and every one can be changed by the operator. Until the operator has
// confirmed each figure against the current rule, the packet is stamped DRAFT.

// Param is one statutory figure the tool depends on.
type Param struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Default string `json:"default"`
	Unit    string `json:"unit"`
	Rule    string `json:"rule"`
	Source  string `json:"source"`
	Checked string `json:"checked"`
}

// The keys of the figures.
const (
	ParamClaimYears     = "claim-years"
	ParamDecisionDays   = "decision-days"
	ParamChecklistStart = "checklist-a12-from"
	ParamVATRate        = "vat-rate-percent"
	ParamReconsiderDays = "reconsider-days"
	ParamAppealDays     = "appeal-days"
)

// Params is the list of figures, in the order the interface shows them.
var Params = []Param{
	{
		Key: ParamClaimYears, Label: "Time to file the refund claim, after the close of the taxable quarter of the sale",
		Default: "2", Unit: "years",
		Rule:    "NIRC Sec. 112(A), as amended (RA 9337; kept by RA 12066)",
		Source:  "https://lawphil.net/statutes/repacts/ra2005/ra_9337_2005.html ; https://lawphil.net/statutes/repacts/ra2024/ra_12066_2024.html",
		Checked: "2026-12-22 (law check); text of Sec. 112(A) read 2026-12-29",
	},
	{
		Key: ParamChecklistStart, Label: "First day of the taxable periods that use checklist Annex A.1.2 (earlier periods use A.1.1)",
		Default: "2025-04-01", Unit: "date",
		Rule:    "RMC No. 37-2025 (10 April 2025), Annexes A.1.1 / A.1.2",
		Source:  "https://bir-cdn.bir.gov.ph/BIR/pdf/RMC%20No.%2037-2025%20Digest.pdf",
		Checked: "digest read 2026-12-29; the annexes themselves were not read",
	},
	{
		Key: ParamDecisionDays, Label: "Time for the BIR to decide, from submission of complete documents",
		Default: "90", Unit: "days",
		Rule:    "NIRC Sec. 112(C) as amended by RA 12066; RR 10-2025 per RMC 37-2025",
		Source:  "https://lawphil.net/statutes/repacts/ra2024/ra_12066_2024.html",
		Checked: "2026-12-22 (law check)",
	},
	{
		Key: ParamReconsiderDays, Label: "Time to ask for reconsideration after a full or partial denial",
		Default: "15", Unit: "days",
		Rule:    "NIRC Sec. 112(C) as amended by RA 12066",
		Source:  "https://lawphil.net/statutes/repacts/ra2024/ra_12066_2024.html",
		Checked: "2026-12-22 (law check)",
	},
	{
		Key: ParamAppealDays, Label: "Time to appeal to the Court of Tax Appeals after the reconsideration is denied",
		Default: "30", Unit: "days",
		Rule:    "NIRC Sec. 112(C) as amended by RA 12066",
		Source:  "https://lawphil.net/statutes/repacts/ra2024/ra_12066_2024.html",
		Checked: "2026-12-22 (law check)",
	},
	{
		Key: ParamVATRate, Label: "VAT rate used only to flag a purchase whose VAT does not look like that rate of its net amount",
		Default: "12", Unit: "percent",
		Rule:    "NIRC Sec. 106(A) / 108(A), as amended by RA 9337",
		Source:  "https://lawphil.net/statutes/repacts/ra2005/ra_9337_2005.html",
		Checked: "not re-checked in this build: check current rules",
	},
}

// Settings are the operator's own values for the figures and whether each
// value has been confirmed. Confirmed holds the value that was confirmed, so
// changing a figure afterwards withdraws its confirmation.
type Settings struct {
	Values    map[string]string `json:"values"`
	Confirmed map[string]string `json:"confirmed"`
}

// Value is the figure in force: the operator's, or the default.
func (s Settings) Value(key string) string {
	if v, ok := s.Values[key]; ok && strings.TrimSpace(v) != "" {
		return v
	}
	for _, p := range Params {
		if p.Key == key {
			return p.Default
		}
	}
	return ""
}

// IsConfirmed reports whether the figure now in force is the one confirmed.
func (s Settings) IsConfirmed(key string) bool {
	c, ok := s.Confirmed[key]
	return ok && c == s.Value(key)
}

// Unconfirmed lists the labels of the figures not yet confirmed.
func (s Settings) Unconfirmed() []string {
	var out []string
	for _, p := range Params {
		if !s.IsConfirmed(p.Key) {
			out = append(out, p.Label)
		}
	}
	return out
}

// ValidateParam checks a value the operator typed for a figure.
func ValidateParam(key, value string) error {
	value = strings.TrimSpace(value)
	switch key {
	case ParamClaimYears:
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 10 {
			return fmt.Errorf("%q is not a number of years between 1 and 10", value)
		}
	case ParamDecisionDays, ParamReconsiderDays, ParamAppealDays:
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 3650 {
			return fmt.Errorf("%q is not a number of days", value)
		}
	case ParamChecklistStart:
		if _, err := ParseDate(value); err != nil || value == "" {
			return fmt.Errorf("%q is not a date in YYYY-MM-DD form", value)
		}
	case ParamVATRate:
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 50 {
			return fmt.Errorf("%q is not a whole percentage", value)
		}
	default:
		return fmt.Errorf("%q is not a figure this tool uses", key)
	}
	return nil
}

func (s Settings) intValue(key string) int {
	n, err := strconv.Atoi(s.Value(key))
	if err != nil {
		// A stored value is validated when it is set; fall back to the default.
		for _, p := range Params {
			if p.Key == key {
				n, _ = strconv.Atoi(p.Default)
			}
		}
	}
	return n
}
