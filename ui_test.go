package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestFilteredCategories(t *testing.T) {
	m := model{categories: []Category{
		{Name: "General"},
		{Name: "Off-topic"},
		{Name: "Politics", Description: "general political chat"},
	}}

	t.Run("no filter returns all", func(t *testing.T) {
		if got := len(m.filteredCategories()); got != 3 {
			t.Errorf("got %d, want 3", got)
		}
	})

	t.Run("filter matches name case-insensitively", func(t *testing.T) {
		m.filter = "polit"
		got := m.filteredCategories()
		if len(got) != 1 || got[0].Name != "Politics" {
			t.Errorf("unexpected match: %+v", got)
		}
	})

	t.Run("filter matches description", func(t *testing.T) {
		m.filter = "GENERAL"
		got := m.filteredCategories()
		// 'General' name match AND 'Politics' description match both contain 'general'
		if len(got) != 2 {
			t.Errorf("expected 2 matches, got %d: %+v", len(got), got)
		}
	})
}

func TestFilteredDiscussions(t *testing.T) {
	m := model{discussions: []Discussion{
		{Name: "Rayner vs Truss", InsertUser: User{Name: "Mike"}},
		{Name: "Market odds today", InsertUser: User{Name: "Alice"}},
		{Name: "Other thread", InsertUser: User{Name: "Mike"}},
	}}
	m.filter = "mike"
	got := m.filteredDiscussions()
	if len(got) != 2 {
		t.Errorf("expected 2 matches for user 'mike', got %d", len(got))
	}
}

func TestKeyFilterModeAppendsRunes(t *testing.T) {
	m := model{filtering: true}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}
	next, _ := m.handleKey(msg)
	m2 := next.(model)
	if m2.filter != "a" {
		t.Errorf("expected filter 'a', got %q", m2.filter)
	}
}

func TestKeyFilterEscCancels(t *testing.T) {
	m := model{filtering: true, filter: "foo"}
	msg := tea.KeyMsg{Type: tea.KeyEsc}
	next, _ := m.handleKey(msg)
	m2 := next.(model)
	if m2.filtering || m2.filter != "" {
		t.Errorf("expected filter cleared, got filtering=%v filter=%q", m2.filtering, m2.filter)
	}
}

func TestKeyFilterEnterCommits(t *testing.T) {
	m := model{filtering: true, filter: "foo"}
	msg := tea.KeyMsg{Type: tea.KeyEnter}
	next, _ := m.handleKey(msg)
	m2 := next.(model)
	if m2.filtering {
		t.Error("expected filtering flag cleared")
	}
	if m2.filter != "foo" {
		t.Errorf("expected filter preserved, got %q", m2.filter)
	}
}

func TestSlashEntersFilterMode(t *testing.T) {
	m := model{mode: modeCategories, categories: []Category{{Name: "x"}}}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}
	next, _ := m.handleKey(msg)
	m2 := next.(model)
	if !m2.filtering {
		t.Error("expected filtering=true after pressing /")
	}
}

func TestStripDuplicateTitle(t *testing.T) {
	title := "Angela Rayner's Liz Truss problem – politicalbetting.com"
	body := `<div><strong>Angela Rayner's Liz Truss problem – politicalbetting.com</strong>
<p>If Sir Keir Starmer ceases to be Labour leader...</p></div>`
	got := stripDuplicateTitle(body, title)
	if strings.Contains(got, "Liz Truss problem</strong>") {
		t.Errorf("expected <strong>title</strong> to be stripped, got:\n%s", got)
	}
	if !strings.Contains(got, "If Sir Keir Starmer") {
		t.Errorf("expected body text preserved, got:\n%s", got)
	}
}

func TestStripDuplicateTitleOnlyAtStart(t *testing.T) {
	title := "Hello"
	body := `<p>Intro.</p><p><strong>Hello</strong> again.</p>`
	got := stripDuplicateTitle(body, title)
	if got != body {
		t.Errorf("expected body unchanged (no leading strong match), got:\n%s", got)
	}
}

func TestStripDuplicateTitleNoMatch(t *testing.T) {
	body := `<p>Some other thing.</p>`
	if got := stripDuplicateTitle(body, "Different Title"); got != body {
		t.Errorf("expected body unchanged, got:\n%s", got)
	}
}

func TestNumberJump(t *testing.T) {
	m := model{mode: modeCategories, categories: []Category{
		{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"},
	}}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}}
	next, _ := m.handleKey(msg)
	m2 := next.(model)
	if m2.catCursor != 2 {
		t.Errorf("expected catCursor=2 (index for '3'), got %d", m2.catCursor)
	}
}

func TestFilteredComments(t *testing.T) {
	m := model{comments: []Comment{
		{InsertUser: User{Name: "eek"}, Body: "<p>First reply</p>"},
		{InsertUser: User{Name: "TheScreamingEagles"}, Body: "<p>Massive wave</p>"},
		{InsertUser: User{Name: "tlg86"}, Body: "<p>https://x.com/foo</p>"},
	}}

	t.Run("no filter returns all with indices", func(t *testing.T) {
		out := m.filteredComments()
		if len(out) != 3 {
			t.Fatalf("want 3 slots, got %d", len(out))
		}
		if out[1].origIdx != 1 {
			t.Errorf("origIdx not preserved: %+v", out)
		}
	})

	t.Run("filter matches username", func(t *testing.T) {
		m.filter = "eagles"
		out := m.filteredComments()
		if len(out) != 1 || out[0].comment.InsertUser.Name != "TheScreamingEagles" {
			t.Errorf("bad match: %+v", out)
		}
	})

	t.Run("filter matches body text after tag strip", func(t *testing.T) {
		m.filter = "massive"
		out := m.filteredComments()
		if len(out) != 1 {
			t.Errorf("want 1 body match, got %d", len(out))
		}
	})
}

func TestCountPrefixAccumulates(t *testing.T) {
	m := model{mode: modeThread}
	for _, r := range "123" {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		next, _ := m.handleKey(msg)
		m = next.(model)
	}
	if m.pendingCount != "123" {
		t.Errorf("expected pendingCount '123', got %q", m.pendingCount)
	}
}

func TestCountPrefixOnlyInThreadMode(t *testing.T) {
	m := model{mode: modeCategories, categories: []Category{{Name: "A"}, {Name: "B"}, {Name: "C"}}}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}}
	next, _ := m.handleKey(msg)
	m2 := next.(model)
	if m2.pendingCount != "" {
		t.Errorf("expected no pendingCount in categories mode, got %q", m2.pendingCount)
	}
	if m2.catCursor != 1 {
		t.Errorf("expected direct-jump cursor=1, got %d", m2.catCursor)
	}
}

func TestJumpToCommentPosResolvesOnPage(t *testing.T) {
	// 491 total comments; page 1 holds newest 30 (indices 0..29 =
	// positions 491..462). Jumping to #491 should land on row 1.
	d := Discussion{CountComments: 491}
	comments := make([]Comment, 30)
	m := model{
		mode:              modeThread,
		currentDiscussion: &d,
		comments:          comments,
		commentsPage:      1,
	}
	m2, cmd := m.jumpToCommentPos(491)
	if cmd != nil {
		t.Error("expected no command (same page)")
	}
	if m2.threadCursor != 1 {
		t.Errorf("expected threadCursor=1 for #491, got %d", m2.threadCursor)
	}
	m3, _ := m.jumpToCommentPos(462)
	if m3.threadCursor != 30 {
		t.Errorf("expected threadCursor=30 for #462, got %d", m3.threadCursor)
	}
}

func TestJumpToCommentPosCrossPage(t *testing.T) {
	// #123 on a 491-comment thread lives on page 13 (total-123=368; 368/30=12).
	// Since we're on page 1, jumpToCommentPos should return a command and
	// stash pendingJumpPos.
	d := Discussion{CountComments: 491, DiscussionID: 7}
	m := model{
		mode:              modeThread,
		currentDiscussion: &d,
		comments:          make([]Comment, 30),
		commentsPage:      1,
		client:            NewClient(),
	}
	m2, cmd := m.jumpToCommentPos(123)
	if cmd == nil {
		t.Error("expected a load command for cross-page jump")
	}
	if m2.pendingJumpPos != 123 {
		t.Errorf("expected pendingJumpPos=123, got %d", m2.pendingJumpPos)
	}
}

func TestJumpToCommentPosOutOfRange(t *testing.T) {
	d := Discussion{CountComments: 491}
	m := model{
		mode:              modeThread,
		currentDiscussion: &d,
		comments:          make([]Comment, 30),
		commentsPage:      1,
	}
	m2, cmd := m.jumpToCommentPos(9999)
	if cmd != nil {
		t.Error("expected no command for out-of-range")
	}
	if !strings.Contains(m2.status, "out of range") {
		t.Errorf("expected out-of-range status, got %q", m2.status)
	}
}

func TestPageForPos(t *testing.T) {
	// 491 total; perPage=30. Position 491 → page 1. Position 462 → page 1.
	// Position 461 → page 2. Position 1 → page 17.
	cases := map[int]int{491: 1, 462: 1, 461: 2, 432: 2, 431: 3, 1: 17, 0: 0, 492: 0}
	for pos, want := range cases {
		if got := pageForPos(491, pos); got != want {
			t.Errorf("pageForPos(491,%d) = %d, want %d", pos, got, want)
		}
	}
}

func TestTotalCommentPages(t *testing.T) {
	cases := map[int]int{0: 1, 1: 1, 30: 1, 31: 2, 60: 2, 61: 3, 491: 17}
	for total, want := range cases {
		if got := totalCommentPages(total); got != want {
			t.Errorf("totalCommentPages(%d) = %d, want %d", total, got, want)
		}
	}
}

func TestCountPrefixConsumedByG(t *testing.T) {
	d := Discussion{CountComments: 491}
	comments := make([]Comment, 30)
	m := model{
		mode:              modeThread,
		currentDiscussion: &d,
		comments:          comments,
		commentsPage:      1,
		pendingCount:      "491",
	}
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}}
	next, _ := m.handleKey(msg)
	m2 := next.(model)
	if m2.pendingCount != "" {
		t.Errorf("expected pendingCount cleared, got %q", m2.pendingCount)
	}
	if m2.threadCursor != 1 {
		t.Errorf("expected cursor on #491 (row 1), got %d", m2.threadCursor)
	}
}
