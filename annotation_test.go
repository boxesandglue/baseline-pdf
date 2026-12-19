package pdf

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

// An annotation without an action, such as the widget of a form field, has no
// /A: the key without a value would break the dictionary.
func TestAnnotationAction(t *testing.T) {
	write := func(a Annotation) string {
		var buf bytes.Buffer
		pw := NewPDFWriter(&buf)
		page := pw.AddPage(pw.NewObject(), 0)
		page.Annotations = []Annotation{a}
		if err := pw.Finish(); err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`(?s)<<\s*/Type /Annot.*?>>`).FindString(buf.String())
		if m == "" {
			t.Fatal("no annotation in the output")
		}
		return m
	}
	hasAction := regexp.MustCompile(`/A[\s<]`)

	if got := write(Annotation{Subtype: "Widget"}); hasAction.MatchString(got) {
		t.Errorf("annotation without action has /A:\n%s", got)
	}
	if got := write(Annotation{Subtype: "Link", Action: "<</S/URI>>"}); !strings.Contains(got, "/A <</S/URI>>") {
		t.Errorf("annotation lacks its action:\n%s", got)
	}
	if got := write(Annotation{Subtype: "Link", Dictionary: Dict{"A": "5 0 R"}}); !strings.Contains(got, "/A 5 0 R") {
		t.Errorf("annotation lacks the action from its dictionary:\n%s", got)
	}
}

func TestTextString(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"ASCII", "a (b) \\", `(a \(b\) \\)`},
		{"Latin-1", "ä", "(\xe4)"},
		{"percent", "100 %", "(100 %)"},
		{"empty", "", "()"},
		{"Greek", "Ω1", `(\376\377\003\251\0001)`},
		// U+2028 and U+295C hold the bytes of "(" and "\".
		{"delimiter bytes", "\u2028\u295c", `(\376\377 \(\)\\)`},
		// U+0D0A holds the bytes of CR and LF.
		{"line end bytes", "\u0d0a", `(\376\377\015\012)`},
		{"outside the BMP", "😀", `(\376\377\330=\336\000)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Serialize(TextString(tc.in)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	// The other text strings keep the hexadecimal form.
	if got, want := Serialize(String("Ω")), "<feff03a9>"; got != want {
		t.Errorf("String: got %s, want %s", got, want)
	}
}
