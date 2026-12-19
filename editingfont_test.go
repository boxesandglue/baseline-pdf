package pdf

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/boxesandglue/textshape/ot"
)

// pdfObject returns the dictionary and the inflated stream of object number n.
func pdfObject(t *testing.T, out []byte, n string) (string, []byte) {
	t.Helper()
	m := regexp.MustCompile(`(?s)\n` + n + ` 0 obj\s*(.*?)\nendobj`).FindSubmatch(out)
	if m == nil {
		t.Fatalf("object %s not found", n)
	}
	dict, stream, ok := bytes.Cut(m[1], []byte("\nstream\n"))
	if !ok {
		return string(dict), nil
	}
	if strings.Contains(string(dict), "/FlateDecode") {
		r, err := zlib.NewReader(bytes.NewReader(stream))
		if err != nil {
			t.Fatal(err)
		}
		if stream, err = io.ReadAll(r); err != nil {
			t.Fatal(err)
		}
	}
	return string(dict), stream
}

// ref returns the object number key refers to in dict.
func ref(t *testing.T, dict, key string) string {
	t.Helper()
	m := regexp.MustCompile(`/` + key + ` \[?(\d+) 0 R`).FindStringSubmatch(dict)
	if m == nil {
		t.Fatalf("no reference %s in\n%s", key, dict)
	}
	return m[1]
}

func TestWriteEditingFont(t *testing.T) {
	const fonts = "../boxesandglue/qa/fonts/upem/fonts/"
	for _, tc := range []struct {
		name, file   string
		variations   map[string]float64
		wantName     string
		descendant   string
		fontFile     string
		subtype      string
		hasCIDToGID  bool
		testChars    string
		wantOutlines ot.Tag
	}{
		{"TrueType", fonts + "CrimsonPro-Regular.ttf", nil, "/CrimsonPro-Regular", "/CIDFontType2", "FontFile2", "", true, "AzäΩ", ot.TagGlyf},
		{"CID-keyed CFF", "../textshape/testdata/fonts/SourceHanSans-Regular.41,4C2E.otf", nil, "/SourceHanSans-Regular", "/CIDFontType0", "FontFile3", "/OpenType", false, "A䰮", ot.TagCFF},
		{"CFF2 instance", cff2FontFile, map[string]float64{"wght": 700}, "_700wght", "/CIDFontType0", "FontFile3", "/OpenType", false, "ABC", ot.TagCFF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := os.Stat(tc.file); err != nil {
				t.Skipf("font fixture missing: %v", err)
			}
			var buf bytes.Buffer
			pw := NewPDFWriter(&buf)
			face, err := pw.LoadFace(tc.file, 0)
			if err != nil {
				t.Fatal(err)
			}
			face.SetVariationSettings(tc.variations)
			// The page uses one character only, as a subset.
			face.RegisterCodepoints(face.Codepoints([]rune("A")))
			page := pw.AddPage(pw.NewObject(), 0)
			page.Faces = []*Face{face}
			obj, err := face.WriteEditingFont()
			if err != nil {
				t.Fatal(err)
			}
			if again, err := face.WriteEditingFont(); err != nil || again != obj {
				t.Errorf("second call returned %v, %v, want the same object", again, err)
			}
			if err := pw.Finish(); err != nil {
				t.Fatal(err)
			}
			out := buf.Bytes()

			font, _ := pdfObject(t, out, strconv.Itoa(int(obj.ObjectNumber)))
			if m := regexp.MustCompile(`/BaseFont (\S+)`).FindStringSubmatch(font); m == nil || !strings.HasSuffix(m[1], tc.wantName) || strings.Contains(m[1], "+") {
				t.Errorf("/BaseFont %v, want %s without a subset tag", m, tc.wantName)
			}
			cid, _ := pdfObject(t, out, ref(t, font, "DescendantFonts"))
			if !strings.Contains(cid, "/Subtype "+tc.descendant+"\n") {
				t.Errorf("descendant font is no %s:\n%.300s", tc.descendant, cid)
			}
			if got := strings.Contains(cid, "/CIDToGIDMap /Identity"); got != tc.hasCIDToGID {
				t.Errorf("/CIDToGIDMap: %v, want %v", got, tc.hasCIDToGID)
			}
			desc, _ := pdfObject(t, out, ref(t, cid, "FontDescriptor"))
			fileDict, program := pdfObject(t, out, ref(t, desc, tc.fontFile))
			if tc.subtype != "" && !strings.Contains(fileDict, "/Subtype "+tc.subtype) {
				t.Errorf("font file is no %s:\n%s", tc.subtype, fileDict)
			}

			embedded, err := ot.ParseFont(program, 0)
			if err != nil {
				t.Fatal(err)
			}
			if !embedded.HasTable(tc.wantOutlines) || !embedded.HasTable(ot.TagCmap) {
				t.Errorf("font program lacks outlines or cmap")
			}
			if got, want := embedded.NumGlyphs(), face.face.Font.NumGlyphs(); got != want {
				t.Errorf("font program has %d glyphs, want %d", got, want)
			}

			// Every character leads to the glyph of the font file.
			_, cmap := pdfObject(t, out, ref(t, font, "ToUnicode"))
			for _, r := range tc.testChars {
				entry := fmt.Sprintf("<%04X><%04X>", face.Codepoint(r), r)
				if !bytes.Contains(cmap, []byte(entry)) {
					t.Errorf("ToUnicode CMap lacks %s for %c", entry, r)
				}
			}
			if bytes.Contains(cmap, []byte("beginbfchar\n<0000>")) {
				t.Error("ToUnicode CMap has an entry for .notdef, which has no character")
			}
			checkBfcharLists(t, cmap)
		})
	}
}

func TestEditingPermitted(t *testing.T) {
	for fsType, want := range map[uint16]bool{
		0x0000: true,  // installable
		0x0002: false, // restricted license
		0x0004: false, // preview and print
		0x0008: true,  // editable
		0x000C: true,  // the least restrictive counts
		0x0104: false, // no subsetting, preview and print
	} {
		if got := editingPermitted(fsType); got != want {
			t.Errorf("fsType %#04x: %v, want %v", fsType, got, want)
		}
	}
}
