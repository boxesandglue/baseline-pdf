package pdf

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/boxesandglue/textshape/ot"
	"github.com/boxesandglue/textshape/subset"
)

// WriteEditingFont writes the whole font to the PDF and returns the font
// object, for the /DR resources of form fields. The font the content of the
// document uses is a subset with the characters in the document, and of no use
// to a viewer that has to draw what the user types into a field. This one has
// all glyphs and a ToUnicode CMap for all characters of the font, so the PDF
// grows by about the size of the font file. Character codes are glyph IDs of
// the font file (Identity-H).
//
// A font with VariationSettings is written as that instance. The font is
// written once, further calls return the same object.
func (face *Face) WriteEditingFont() (*Object, error) {
	if face.editingFont != nil {
		return face.editingFont, nil
	}
	Logger.Info("Write font for form fields to PDF", "filename", face.Filename, "psname", face.PostscriptName)
	if !face.allowsEditing() {
		Logger.Warn("The font does not permit embedding for editing, but it is used in a form field", "filename", face.Filename, "psname", face.PostscriptName)
	}

	// The subsetter is also the way to a font without variation axes, to a
	// single font of a collection and to CID = GID in a CID-keyed CFF font.
	glyphs := make([]ot.GlyphID, face.face.Font.NumGlyphs())
	identity := make(map[ot.GlyphID]ot.GlyphID, len(glyphs))
	for i := range glyphs {
		glyphs[i] = ot.GlyphID(i)
		identity[ot.GlyphID(i)] = ot.GlyphID(i)
	}
	input := face.addToInput(newPDFFontInput(), glyphs)
	input.Flags |= subset.FlagRetainGIDs
	plan, err := subset.CreatePlan(face.face.Font, input)
	if err != nil {
		return nil, err
	}
	program, err := plan.Execute()
	if err != nil {
		return nil, err
	}

	// A viewer looks up the code of a typed character in the ToUnicode CMap,
	// so glyphs that have no character stay out of it.
	var cmapGlyphs []ot.GlyphID
	if cmap := face.face.Cmap(); cmap != nil {
		cmapGlyphs = slices.Sorted(maps.Keys(cmap.CollectReverseMapping()))
	}

	obj := face.pw.NewObject()
	if err = face.writeType0(obj, type0Font{
		name:       fontNamePDF(face.face, "") + instanceSuffix(face.variationSettings),
		program:    program,
		glyphs:     glyphs,
		cmapGlyphs: cmapGlyphs,
		reverseMap: identity,
		full:       true,
	}); err != nil {
		return nil, err
	}
	face.editingFont = obj
	return obj, nil
}

// instanceSuffix returns the part of a font name that tells the instances of a
// variable font apart, such as "_700wght" (Adobe Technical Note #5902). A
// subset has its tag for that.
func instanceSuffix(variations map[string]float64) string {
	var b strings.Builder
	for _, axis := range slices.Sorted(maps.Keys(variations)) {
		b.WriteByte('_')
		b.WriteString(strconv.FormatFloat(variations[axis], 'f', -1, 64))
		b.WriteString(strings.TrimSpace(axis))
	}
	return b.String()
}

// allowsEditing reports whether the embedding permissions of the font (fsType
// in the OS/2 table) allow it in a document that can be edited, as a form can.
func (face *Face) allowsEditing() bool {
	data, err := face.face.Font.TableData(ot.TagOS2)
	if err != nil {
		return true
	}
	os2, err := ot.ParseOS2(data)
	if err != nil {
		return true
	}
	return editingPermitted(os2.FsType)
}

// editingPermitted evaluates the usage permissions of fsType: 0 is installable
// embedding, bit 1 restricted license, bit 2 preview and print, bit 3 editable.
// If old fonts have more than one bit set, the least restrictive counts.
func editingPermitted(fsType uint16) bool {
	const (
		usageMask = 0x000F
		editable  = 0x0008
	)
	return fsType&usageMask == 0 || fsType&editable != 0
}
