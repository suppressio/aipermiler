package claude_test

import (
	"strings"
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/claude"
)

// frame draws one full panel frame: clear + home, then the lines, as a TUI does.
func frame(lines ...string) string {
	var b strings.Builder
	b.WriteString("\x1b[2J\x1b[H")
	for _, l := range lines {
		b.WriteString(l)
		b.WriteString("\r\n")
	}
	return b.String()
}

func screenLines(t *testing.T, raw string) []string {
	t.Helper()
	return claude.RenderScreenForTest([]byte(raw))
}

func TestScreenRendersPlainLines(t *testing.T) {
	t.Parallel()
	lines := screenLines(t, frame(" Usage", " Current session", "  30% used"))
	if lines[0] != " Usage" || lines[1] != " Current session" || lines[2] != "  30% used" {
		t.Fatalf("lines = %q", lines[:4])
	}
	if strings.TrimSpace(lines[49]) != "" {
		t.Fatalf("last row = %q, want blank", lines[49])
	}
}

// A cursor move can replace a space: stripping escapes would glue the words.
func TestScreenCursorMoveReplacesSpace(t *testing.T) {
	t.Parallel()
	lines := screenLines(t, "\x1b[2J\x1b[HCurrent\x1b[1Csession\r\n12%\x1b[1Cused\r\n")
	if lines[0] != "Current session" || lines[1] != "12% used" {
		t.Fatalf("lines = %q, %q", lines[0], lines[1])
	}
}

// A redraw repaints in place: only the final state is on the screen.
func TestScreenRedrawOverwritesInPlace(t *testing.T) {
	t.Parallel()
	raw := frame(" Usage", " Current session", "  ███ 12% used", "  Resets 9:30pm (UTC)") +
		"\x1b[3;1H\x1b[2K  ██ 30% used"
	lines := screenLines(t, raw)
	if lines[2] != "  ██ 30% used" {
		t.Fatalf("line 3 = %q, want the redrawn one", lines[2])
	}
	if lines[3] != "  Resets 9:30pm (UTC)" {
		t.Fatalf("line 4 = %q, want untouched", lines[3])
	}
}

// A frame cleared and redrawn leaves nothing of the older one.
func TestScreenFullRedrawDropsTheOlderFrame(t *testing.T) {
	t.Parallel()
	raw := frame(" Bonus pool", "  5% used") + frame(" Usage", " Current session", "  30% used")
	lines := screenLines(t, raw)
	if lines[0] != " Usage" || lines[1] != " Current session" || strings.Contains(strings.Join(lines, "\n"), "Bonus") {
		t.Fatalf("lines = %q", lines[:4])
	}
}

func TestScreenEraseLineAndDisplay(t *testing.T) {
	t.Parallel()
	raw := "\x1b[2J\x1b[Haaa\r\nbbb\r\nccc" + "\x1b[2;1H\x1b[2K" + "\x1b[3;2H\x1b[0J"
	lines := screenLines(t, raw)
	if lines[0] != "aaa" || lines[1] != "" || lines[2] != "c" {
		t.Fatalf("lines = %q", lines[:3])
	}
}

// The screen is the PTY's size: a longer line wraps to the next row.
func TestScreenWrapsAtThePTYWidth(t *testing.T) {
	t.Parallel()
	raw := "\x1b[2J\x1b[H" + strings.Repeat("a", 141)
	lines := screenLines(t, raw)
	if len(lines[0]) != 140 || lines[1] != "a" {
		t.Fatalf("row0 len = %d, row1 = %q", len(lines[0]), lines[1])
	}
}

// The alternative screen (1049h) clears; OSC titles and charsets are skipped.
func TestScreenAltScreenAndOsc(t *testing.T) {
	t.Parallel()
	raw := "\x1b[?1049h\x1b[2J\x1b[Hold\x1b[?1049l\x1b[2J\x1b[H\x1b]0;title\x07new\x1b(B"
	lines := screenLines(t, raw)
	if lines[0] != "new" || strings.Contains(strings.Join(lines, "\n"), "old") {
		t.Fatalf("lines = %q", lines[:2])
	}
}

// Scrolling at the bottom row moves the lines up.
func TestScreenScrollsAtTheBottom(t *testing.T) {
	t.Parallel()
	raw := "\x1b[2J\x1b[H" + "\x1b[50;1Hbottom\r\nnext"
	lines := screenLines(t, raw)
	if lines[48] != "bottom" || lines[49] != "next" {
		t.Fatalf("rows 49-50 = %q, %q", lines[48], lines[49])
	}
}
