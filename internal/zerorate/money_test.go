package zerorate

import (
	"strings"
	"testing"
)

func TestParseAmountAcceptsBothGroupings(t *testing.T) {
	cases := map[string]Minor{
		"0":               0,
		"1234.5":          123450,
		"1,234.50":        123450,
		"1,234,567.89":    123456789,
		"12,34,567.89":    123456789,
		"1,00,000":        10000000,
		"100,000":         10000000,
		"₱ 2,500":         250000,
		"  7.05 ":         705,
		"999999999999.99": 99999999999999,
	}
	for in, want := range cases {
		got, err := ParseAmount(in)
		if err != nil || got != want {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
}

func TestParseAmountRefusesWhatStrippingCommasWouldMisread(t *testing.T) {
	// Trap 25: each of these became a number 10 or 100 times too large in an
	// earlier tool that stripped commas.
	for _, in := range []string{"1,5", "1,00,00", "80,50", "1,2345", ",100", "100,", "1.234,50", "12,3,456", "", "-5", "1.005", "abc", "1 000"} {
		if got, err := ParseAmount(in); err == nil {
			t.Errorf("ParseAmount(%q) = %d, want an error", in, got)
		}
	}
}

func TestParseAmountErrorRepeatsWhatWasTyped(t *testing.T) {
	_, err := ParseAmount("80,50")
	if err == nil || !strings.Contains(err.Error(), `"80,50"`) {
		t.Fatalf("error %v does not say what was typed", err)
	}
}

func TestParseRate(t *testing.T) {
	r, err := ParseRate("56.123456")
	if err != nil || r != 56123456 {
		t.Fatalf("got %d %v", r, err)
	}
	for _, in := range []string{"56,12", "0", "0.000000", "1.1234567", "", "-1"} {
		if _, err := ParseRate(in); err == nil {
			t.Errorf("ParseRate(%q) accepted", in)
		}
	}
	if s := Rate(56500000).String(); s != "56.5000" {
		t.Errorf("Rate string %q", s)
	}
	if s := Rate(56123456).String(); s != "56.123456" {
		t.Errorf("Rate string %q", s)
	}
}

func TestToPesoRoundsHalfUpExactly(t *testing.T) {
	// USD 0.01 at 56.50 = PHP 0.565 -> 0.57 (half up).
	if got := ToPeso(1, 56500000); got != 57 {
		t.Errorf("got %d", got)
	}
	// USD 0.01 at 56.54 = 0.5654 -> 0.57; at 56.44 = 0.5644 -> 0.56.
	if got := ToPeso(1, 56440000); got != 56 {
		t.Errorf("got %d", got)
	}
	// A large amount does not overflow: USD 9,999,999,999.99 at 58.123456.
	got := ToPeso(999999999999, 58123456)
	// 999999999999 × 58123456 / 1e6 = 58123455999941.876544 -> 58123455999942
	if got != 58123455999942 {
		t.Errorf("large conversion = %d", got)
	}
}

func TestShare(t *testing.T) {
	if got := Share(100, 1, 3); got != 33 {
		t.Errorf("100/3 = %d", got)
	}
	if got := Share(100, 2, 3); got != 67 {
		t.Errorf("200/3 = %d", got)
	}
	if got := Share(1, 1, 2); got != 1 { // exactly one half rounds up
		t.Errorf("1/2 = %d", got)
	}
	if got := Share(5, 1, 0); got != 0 {
		t.Errorf("zero denominator = %d", got)
	}
}

func TestMinorString(t *testing.T) {
	for m, want := range map[Minor]string{0: "0.00", 5: "0.05", 123456789: "1,234,567.89", 100000: "1,000.00", -150: "-1.50"} {
		if got := m.String(); got != want {
			t.Errorf("%d -> %q want %q", m, got, want)
		}
	}
}
