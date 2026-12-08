package main

// glyphSet is the family of status glyphs the app draws in front of card
// lines, filter rows and status-bar counts. The Nerd Font set is the default
// look; the plain set uses widely available Unicode so a terminal font without
// Nerd Font glyphs (a phone terminal app, say) shows symbols, not tofu boxes.
// Every member of both sets is exactly one cell wide, so width, truncation and
// wrap math is the same whichever set is active.
type glyphSet struct {
	linkedPR       string // a linked pull request (card PR lines, PR list rows, status-bar PR count)
	subIssueParent string // a card with sub-issues, followed by "done/total"
	subIssueChild  string // a card with a parent issue, followed by "#<parent>"
	blockedBy      string // a card blocked by open issues
	blocking       string // a card blocking other open issues, followed by the count
	working        string // the spinner after the title of a card carrying the working label
}

// The Nerd Font glyphs (Private Use Area codepoints), as they render in a
// patched font: linkedPRGlyph marks a linked pull request; subIssueParentGlyph
// a card with sub-issues, followed by "done/total" (e.g. "<glyph> 2/3"); subIssueChildGlyph
// a card with a parent, followed by "#<parent>" (e.g. "<glyph> #12", nf-md-arrow_right_top,
// pointing up-right toward the parent rather than down so the direction reads
// as "points to its parent"); blockedByGlyph a card blocked by open issues,
// followed by up to 3 blockers and a "+N" remainder (e.g. "<glyph> #1 #2 #3 +2");
// blockingGlyph a card blocking other open issues, followed by the open count
// (e.g. "<glyph> 3"); workingGlyph the spinner after a working card's title.
const (
	linkedPRGlyph       = "\ue728"
	subIssueParentGlyph = "\U000F0645"
	subIssueChildGlyph  = "\U000F17AB"
	blockedByGlyph      = "\U000F00AD"
	blockingGlyph       = "\U000F0CD8"
	workingGlyph        = "\uf110"
)

// nerdGlyphs is the Nerd Font set.
var nerdGlyphs = glyphSet{
	linkedPR:       linkedPRGlyph,
	subIssueParent: subIssueParentGlyph,
	subIssueChild:  subIssueChildGlyph,
	blockedBy:      blockedByGlyph,
	blocking:       blockingGlyph,
	working:        workingGlyph,
}

// plainGlyphs is the set for fonts without Nerd Font glyphs. Each member is a
// neutral-width character from the Arrows, Mathematical Operators or Geometric
// blocks, covered by every common monospace font.
var plainGlyphs = glyphSet{
	linkedPR:       "\u21c4", // ⇄
	subIssueParent: "\u229e", // ⊞
	subIssueChild:  "\u21b3", // ↳
	blockedBy:      "\u2298", // ⊘
	blocking:       "\u22a3", // ⊣
	working:        "\u21bb", // ↻
}

// glyphPref is the user's glyph set preference. The zero value is glyphAuto,
// so a Board that never sets it picks the set from its layout alone.
// main.go's glyphPrefFor sets it from the glyphs: config key.
type glyphPref int

const (
	glyphAuto glyphPref = iota
	glyphNerd
	glyphPlain
)

// glyphs returns the active glyph set, the single accessor every render site
// and width computation reads: auto is plain in the compact layout and Nerd
// otherwise, nerd and plain force one set in both layouts.
func (b Board) glyphs() glyphSet {
	switch b.glyphPref {
	case glyphNerd:
		return nerdGlyphs
	case glyphPlain:
		return plainGlyphs
	}
	if b.compact() {
		return plainGlyphs
	}
	return nerdGlyphs
}
