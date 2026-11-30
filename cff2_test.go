package pdf

import (
	"errors"
	"os"
	"testing"
)

// TestLoadFaceRejectsCFF2 checks that a CFF2 font is refused when it is
// loaded. The subsetter cannot write CFF2, so the font would otherwise be
// embedded without glyphs and its text would be invisible.
func TestLoadFaceRejectsCFF2(t *testing.T) {
	const fontFile = "../textshape/harfbuzz-tests/fonts/NotoSansCJK-VF.abc.otf"
	data, err := os.ReadFile(fontFile)
	if err != nil {
		t.Skipf("font fixture missing: %v", err)
	}
	pw := NewPDFWriter(nil)
	if _, err := pw.LoadFace(fontFile, 0); !errors.Is(err, ErrCFF2NotSupported) {
		t.Errorf("LoadFace: got error %v, want ErrCFF2NotSupported", err)
	}
	if _, err := pw.NewFaceFromData(data, 0); !errors.Is(err, ErrCFF2NotSupported) {
		t.Errorf("NewFaceFromData: got error %v, want ErrCFF2NotSupported", err)
	}
}
