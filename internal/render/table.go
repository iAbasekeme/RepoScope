package render

import (
	"io"
	"strings"
	"unicode/utf8"
)

// Cell is a table cell. Style (optional) is applied after padding so ANSI
// escape codes never break column alignment.
type Cell struct {
	Text  string
	Style func(string) string
}

// Table is a simple left-aligned text table.
type Table struct {
	Headers []string
	Rows    [][]Cell
	// HeaderStyle is applied to header cells (optional).
	HeaderStyle func(string) string
	// Indent is prepended to every line.
	Indent string
	// Gap is the number of spaces between columns (default 2).
	Gap int
}

// Plain makes an unstyled cell.
func Plain(s string) Cell { return Cell{Text: s} }

// AddRow appends a row of cells.
func (t *Table) AddRow(cells ...Cell) { t.Rows = append(t.Rows, cells) }

// Render writes the table to w.
func (t *Table) Render(w io.Writer) error {
	gap := t.Gap
	if gap <= 0 {
		gap = 2
	}
	cols := len(t.Headers)
	for _, r := range t.Rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	widths := make([]int, cols)
	measure := func(i int, s string) {
		if n := utf8.RuneCountInString(s); n > widths[i] {
			widths[i] = n
		}
	}
	for i, h := range t.Headers {
		measure(i, h)
	}
	for _, r := range t.Rows {
		for i, c := range r {
			measure(i, c.Text)
		}
	}

	var b strings.Builder
	writeLine := func(cells []Cell) {
		b.WriteString(t.Indent)
		for i, c := range cells {
			text := c.Text
			if i < len(cells)-1 {
				text += strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c.Text)+gap)
			}
			if c.Style != nil {
				// Style only the content, keep padding unstyled.
				padding := text[len(c.Text):]
				text = c.Style(c.Text) + padding
			}
			b.WriteString(text)
		}
		b.WriteString("\n")
	}

	if len(t.Headers) > 0 {
		hdr := make([]Cell, len(t.Headers))
		for i, h := range t.Headers {
			hdr[i] = Cell{Text: h, Style: t.HeaderStyle}
		}
		writeLine(hdr)
	}
	for _, r := range t.Rows {
		writeLine(r)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
