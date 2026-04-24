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
