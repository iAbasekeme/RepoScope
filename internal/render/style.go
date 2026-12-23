package render

import (
	"encoding/json"
	"io"
	"os"
)

// Styler applies ANSI styles when enabled.
type Styler struct {
	Enabled bool
}

// NewStyler enables color only if allowed and the output is a terminal.
// The NO_COLOR convention (https://no-color.org) is honored.
func NewStyler(w io.Writer, noColor bool) Styler {
	if noColor || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return Styler{}
	}
	return Styler{Enabled: IsTerminal(w)}
}

// IsTerminal reports whether v is an *os.File attached to a terminal.
func IsTerminal(v any) bool {
	f, ok := v.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func (s Styler) wrap(code, str string) string {
	if !s.Enabled || str == "" {
		return str
	}
	return "\x1b[" + code + "m" + str + "\x1b[0m"
}

func (s Styler) Bold(str string) string   { return s.wrap("1", str) }
func (s Styler) Dim(str string) string    { return s.wrap("2", str) }
func (s Styler) Red(str string) string    { return s.wrap("31", str) }
func (s Styler) Green(str string) string  { return s.wrap("32", str) }
func (s Styler) Yellow(str string) string { return s.wrap("33", str) }
func (s Styler) Cyan(str string) string   { return s.wrap("36", str) }

// BoldGreen highlights a "winning" value.
func (s Styler) BoldGreen(str string) string { return s.wrap("1;32", str) }

// JSON writes v as indented JSON.
func JSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
