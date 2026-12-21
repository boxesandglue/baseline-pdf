package pdf

import (
	"bytes"
	"regexp"
	"testing"
)

// TestPageWithoutResources verifies that a page whose content stream uses
// no resources still gets the required /Resources entry (baseline-pdf#10).
func TestPageWithoutResources(t *testing.T) {
	var buf bytes.Buffer
	pw := NewPDFWriter(&buf)
	obj := pw.NewObject()
	obj.Data.WriteString("1 0 0 rg 0 0 50 50 re f")
	pw.AddPage(obj, 0)
	if err := pw.FinishAndClose(); err != nil {
		t.Fatalf("FinishAndClose: %v", err)
	}
	page := regexp.MustCompile(`(?s)<<[^<>]*/Type /Page\b.*?\n>>`)
	m := page.Find(buf.Bytes())
	if m == nil {
		t.Fatalf("no page object in output:\n%s", buf.String())
	}
	if !bytes.Contains(m, []byte("/Resources")) {
		t.Errorf("page object has no /Resources entry:\n%s", m)
	}
}
