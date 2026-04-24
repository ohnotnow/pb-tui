package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// stripped returns the rendered output with ANSI escapes removed, for readable
// assertions.
func stripped(s string) string { return ansi.Strip(s) }

func TestRenderPlainParagraph(t *testing.T) {
	got := stripped(RenderHTML("<p>Hello world.</p>", 80))
	if got != "Hello world." {
		t.Errorf("got %q", got)
	}
}

func TestRenderMultipleParagraphs(t *testing.T) {
	got := stripped(RenderHTML("<p>First.</p><p>Second.</p>", 80))
	want := "First.\n\nSecond."
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestRenderBoldItalic(t *testing.T) {
	// Lipgloss strips escapes when stdout is not a TTY (i.e. in `go test`);
	// that's fine — the important thing is the text content round-trips correctly.
	out := stripped(RenderHTML("<p>This is <strong>bold</strong> and <em>italic</em>.</p>", 80))
	if out != "This is bold and italic." {
		t.Errorf("got %q", out)
	}
}

func TestRenderLink(t *testing.T) {
	got := stripped(RenderHTML(`<p>See <a href="https://example.com/x">this page</a> for details.</p>`, 80))
	if !strings.Contains(got, "this page") {
		t.Errorf("missing link text: %q", got)
	}
	if !strings.Contains(got, "https://example.com/x") {
		t.Errorf("missing link URL: %q", got)
	}
}

func TestRenderBlockquote(t *testing.T) {
	got := stripped(RenderHTML("<blockquote><p>Quoted thing.</p></blockquote>", 80))
	if !strings.HasPrefix(got, "│ ") {
		t.Errorf("expected blockquote prefix, got %q", got)
	}
}

func TestRenderList(t *testing.T) {
	got := stripped(RenderHTML("<ul><li>alpha</li><li>beta</li></ul>", 80))
	if !strings.Contains(got, "• alpha") || !strings.Contains(got, "• beta") {
		t.Errorf("list items not rendered: %q", got)
	}
}

func TestRenderImagePlaceholder(t *testing.T) {
	got := stripped(RenderHTML(`<p>See this: <img src="x.png" alt="cat"></p>`, 80))
	if !strings.Contains(got, "[img: cat]") {
		t.Errorf("missing image placeholder: %q", got)
	}
}

func TestRenderWrapsToWidth(t *testing.T) {
	long := "one two three four five six seven eight nine ten eleven twelve thirteen fourteen"
	got := stripped(RenderHTML("<p>"+long+"</p>", 30))
	for _, line := range strings.Split(got, "\n") {
		if ansi.StringWidth(line) > 30 {
			t.Errorf("line exceeds width 30: %q (width %d)", line, ansi.StringWidth(line))
		}
	}
}

func TestRenderEmptyInput(t *testing.T) {
	if RenderHTML("", 80) != "" {
		t.Error("expected empty string for empty input")
	}
	if RenderHTML("   ", 80) != "" {
		t.Error("expected empty string for whitespace")
	}
}

// Check the real fixtures render without panic and produce non-empty output
// for posts that have bodies.
func TestRenderLiveFixtures(t *testing.T) {
	b, err := os.ReadFile("tests/fixtures/discussions.json")
	if err != nil {
		t.Fatal(err)
	}
	var ds []Discussion
	if err := json.Unmarshal(b, &ds); err != nil {
		t.Fatal(err)
	}
	if len(ds) == 0 {
		t.Skip("no discussions in fixture")
	}
	for _, d := range ds {
		if d.Body == "" {
			continue
		}
		out := RenderHTML(d.Body, 80)
		if stripped(out) == "" {
			t.Errorf("discussion %d rendered empty from body %q", d.DiscussionID, d.Body)
		}
	}
}
