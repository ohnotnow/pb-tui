package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/net/html"
)

var (
	styleBold       = lipgloss.NewStyle().Bold(true)
	styleItalic     = lipgloss.NewStyle().Italic(true)
	styleCode       = lipgloss.NewStyle().Foreground(lipgloss.Color("81"))
	styleLink       = lipgloss.NewStyle().Foreground(lipgloss.Color("33")).Underline(true)
	styleLinkURL    = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	styleBlockquote = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Italic(true)
)

// RenderHTML converts a Vanilla post body (HTML) into styled terminal text
// word-wrapped to the given width.
func RenderHTML(body string, width int) string {
	if strings.TrimSpace(body) == "" {
		return ""
	}
	if width < 20 {
		width = 80
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return body
	}
	r := &renderer{width: width}
	r.walk(doc)
	r.flushPara()
	return r.output()
}

type block struct {
	prefix string // e.g. "> " for blockquotes, "• " for list items
	text   string // may contain ANSI escapes
	pre    bool   // if true, do not word-wrap
}

type renderer struct {
	width  int
	blocks []block
	// active paragraph being built
	buf     strings.Builder
	prefix  string // blockquote / list prefix for the current paragraph
	inPre   int
	styles  []lipgloss.Style
	skipPar bool // suppress next paragraph break (e.g. just emitted a list item)
}

func (r *renderer) pushStyle(s lipgloss.Style) { r.styles = append(r.styles, s) }
func (r *renderer) popStyle() {
	if n := len(r.styles); n > 0 {
		r.styles = r.styles[:n-1]
	}
}

func (r *renderer) writeText(s string) {
	if s == "" {
		return
	}
	if r.inPre == 0 {
		s = collapseWS(s)
	}
	if s == "" {
		return
	}
	if len(r.styles) > 0 {
		// Apply styles from outermost in.
		out := s
		for i := len(r.styles) - 1; i >= 0; i-- {
			out = r.styles[i].Render(out)
		}
		r.buf.WriteString(out)
	} else {
		r.buf.WriteString(s)
	}
}

func collapseWS(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, c := range s {
		switch c {
		case '\n', '\r', '\t', ' ':
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
		default:
			b.WriteRune(c)
			prevSpace = false
		}
	}
	return b.String()
}

func (r *renderer) flushPara() {
	text := r.buf.String()
	r.buf.Reset()
	if strings.TrimSpace(ansi.Strip(text)) == "" {
		return
	}
	r.blocks = append(r.blocks, block{
		prefix: r.prefix,
		text:   text,
		pre:    r.inPre > 0,
	})
}

func (r *renderer) walk(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		r.writeText(n.Data)
		return
	case html.ElementNode:
		r.enter(n)
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			r.walk(c)
		}
		r.exit(n)
		return
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			r.walk(c)
		}
	}
}

func (r *renderer) enter(n *html.Node) {
	switch n.Data {
	case "p", "div":
		r.flushPara()
	case "br":
		// hard line-break: flush as its own block
		r.flushPara()
	case "strong", "b":
		r.pushStyle(styleBold)
	case "em", "i":
		r.pushStyle(styleItalic)
	case "code":
		r.pushStyle(styleCode)
	case "pre":
		r.flushPara()
		r.inPre++
	case "blockquote":
		r.flushPara()
		r.prefix = "│ "
		r.pushStyle(styleBlockquote)
	case "ul", "ol":
		r.flushPara()
	case "li":
		r.flushPara()
		r.prefix = "• "
	case "a":
		r.pushStyle(styleLink)
	case "img":
		alt := attr(n, "alt")
		src := attr(n, "src")
		if alt == "" {
			alt = src
		}
		r.writeText("[img: " + alt + "]")
	case "h1", "h2", "h3", "h4", "h5", "h6":
		r.flushPara()
		r.pushStyle(styleBold)
	}
}

func (r *renderer) exit(n *html.Node) {
	switch n.Data {
	case "p", "div":
		r.flushPara()
	case "strong", "b", "em", "i", "code":
		r.popStyle()
	case "pre":
		r.flushPara()
		if r.inPre > 0 {
			r.inPre--
		}
	case "blockquote":
		r.flushPara()
		r.prefix = ""
		r.popStyle()
	case "ul", "ol":
		r.flushPara()
	case "li":
		r.flushPara()
		r.prefix = ""
	case "a":
		r.popStyle()
		if href := attr(n, "href"); href != "" {
			r.buf.WriteString(" ")
			r.buf.WriteString(styleLinkURL.Render("(" + href + ")"))
		}
	case "h1", "h2", "h3", "h4", "h5", "h6":
		r.flushPara()
		r.popStyle()
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func (r *renderer) output() string {
	var out strings.Builder
	for i, b := range r.blocks {
		if i > 0 {
			out.WriteString("\n\n")
		}
		prefix := b.prefix
		avail := r.width - ansi.StringWidth(prefix)
		if avail < 10 {
			avail = 10
		}
		text := strings.TrimSpace(b.text)
		if b.pre {
			// Preserve newlines, prefix each line.
			for i, line := range strings.Split(text, "\n") {
				if i > 0 {
					out.WriteString("\n")
				}
				out.WriteString(prefix)
				out.WriteString(line)
			}
			continue
		}
		wrapped := ansi.Wordwrap(text, avail, " -")
		for i, line := range strings.Split(wrapped, "\n") {
			if i > 0 {
				out.WriteString("\n")
			}
			out.WriteString(prefix)
			out.WriteString(line)
		}
	}
	return out.String()
}
