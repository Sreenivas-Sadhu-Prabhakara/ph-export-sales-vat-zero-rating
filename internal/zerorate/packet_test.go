package zerorate

import (
	"bytes"
	"strings"
	"testing"
)

func TestPacketIsDraftUntilEveryFigureIsConfirmed(t *testing.T) {
	r := example(t)
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	p := BuildPacket(r, c)
	if !p.Draft || p.Stamp != "DRAFT" {
		t.Fatalf("unconfirmed packet stamped %q", p.Stamp)
	}
	confirmAll(r)
	c, _ = ComputeClaim(r, "2025-06-30", testToday)
	p = BuildPacket(r, c)
	if p.Draft || !strings.Contains(p.Stamp, "CHECK BEFORE FILING") {
		t.Fatalf("confirmed packet stamped %q, reasons %v", p.Stamp, p.Reasons)
	}
	if !strings.Contains(p.Notice, "not BIR Form No. 1914") {
		t.Error("the packet does not say its layout is the tool's own")
	}
}

func TestBlockedPacketCarriesNoRefundFigure(t *testing.T) {
	r := example(t)
	r.Quarters[0].OutputVAT = nil
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	p := BuildPacket(r, c)
	if !strings.HasPrefix(p.Stamp, "NOT READY") {
		t.Fatalf("stamp %q", p.Stamp)
	}
	for _, s := range p.Sections {
		if s.ID == "computation" {
			t.Fatal("a blocked packet shows the computation")
		}
	}
}

func TestA12PacketHasTwoBundles(t *testing.T) {
	r := example(t)
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	ids := []string{}
	for _, s := range BuildPacket(r, c).Sections {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, ",") != "sales,purchases,computation,emb,bir" {
		t.Fatalf("sections %v", ids)
	}
}

func TestCSVKeepsTheNoticeAndDefusesFormulas(t *testing.T) {
	r := example(t)
	r.Sales[0].Invoice.Buyer = "=HYPERLINK(\"x\")"
	c, _ := ComputeClaim(r, "2025-06-30", testToday)
	var buf bytes.Buffer
	if err := WriteCSV(&buf, BuildPacket(r, c), "sales"); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "not BIR Form No. 1914") || !strings.HasPrefix(out, "DRAFT") {
		t.Errorf("csv header: %.200s", out)
	}
	if strings.Contains(out, ",=HYPERLINK") || !strings.Contains(out, "'=HYPERLINK") {
		t.Errorf("formula not defused")
	}
	if !strings.Contains(out, "Incomplete — not counted") {
		t.Error("the incomplete sale is not marked in the schedule")
	}
	if err := WriteCSV(&buf, BuildPacket(r, c), "nope"); err == nil {
		t.Error("unknown section accepted")
	}
}
