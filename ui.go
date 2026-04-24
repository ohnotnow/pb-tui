package main

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// forumName is shown in the top bar. TODO: hoist to a --forum flag / config
// file when the client grows to handle more than one Vanilla forum.
const forumName = "politicalbetting.com"

type mode int

const (
	modeCategories mode = iota
	modeDiscussions
	modeThread
)

type model struct {
	client *Client
	mode   mode
	width  int
	height int

	// categories view
	categories []Category
	catCursor  int

	// discussions view
	currentCategory *Category
	discussions     []Discussion
	discCursor      int
	discPage        int

	// thread view
	currentDiscussion *Discussion
	comments          []Comment
	commentsPage      int // 1-indexed; 1 = newest 30 comments
	threadCursor      int // 0 = OP, 1..N = comments[threadCursor-1]

	// When a cross-page jump is in flight, holds the target comment position.
	// Consumed by the next commentsMsg handler.
	pendingJumpPos int

	// right-pane preview (shared across modes)
	previewLines  []string
	previewOffset int

	// filter
	filtering bool
	filter    string

	// vim-style count prefix (thread mode only)
	pendingCount string

	loading bool
	status  string
	err     string
}

func initialModel() model {
	return model{
		client: NewClient(),
		mode:   modeCategories,
		status: "Loading categories…",
	}
}

// ---------- messages ----------

type categoriesMsg struct {
	items []Category
	err   error
}

type discussionsMsg struct {
	items []Discussion
	page  int
	err   error
}

type commentsMsg struct {
	items []Comment
	page  int
	err   error
}

// ---------- commands ----------

func loadCategoriesCmd(c *Client) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		items, err := c.Categories(ctx)
		return categoriesMsg{items, err}
	}
}

func loadDiscussionsCmd(c *Client, categoryID, page int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		items, err := c.Discussions(ctx, categoryID, page)
		return discussionsMsg{items, page, err}
	}
}

func loadCommentsCmd(c *Client, discussionID, page int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		items, err := c.Comments(ctx, discussionID, page)
		return commentsMsg{items, page, err}
	}
}

// totalCommentPages returns how many API pages are needed to hold `total` comments.
func totalCommentPages(total int) int {
	if total <= 0 {
		return 1
	}
	return (total + defaultPerPage - 1) / defaultPerPage
}

// pageForPos returns the 1-indexed API page that contains comment #pos, or 0
// if the position is out of range.
func pageForPos(total, pos int) int {
	if pos < 1 || pos > total {
		return 0
	}
	// k = 0-indexed distance from the newest comment
	k := total - pos
	return k/defaultPerPage + 1
}

// origIdxForPos returns the index within its page where comment #pos lives.
func origIdxForPos(total, pos int) int {
	k := total - pos
	return k % defaultPerPage
}

// ---------- Bubble Tea ----------

func (m model) Init() tea.Cmd {
	return loadCategoriesCmd(m.client)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.refreshPreview()
		return m, nil

	case categoriesMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.categories = msg.items
		m.catCursor = 0
		m.status = fmt.Sprintf("%d categories", len(msg.items))
		m.refreshPreview()
		return m, nil

	case discussionsMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.discussions = msg.items
		m.discPage = msg.page
		m.discCursor = 0
		if len(msg.items) == 0 {
			m.status = "No discussions on this page."
		} else {
			m.status = fmt.Sprintf("page %d · %d discussions", msg.page, len(msg.items))
		}
		m.refreshPreview()
		return m, nil

	case commentsMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err.Error()
			return m, nil
		}
		m.comments = msg.items
		m.commentsPage = msg.page
		total := 0
		if m.currentDiscussion != nil {
			total = m.currentDiscussion.CountComments
		}
		// Resolve any cross-page jump that triggered this load.
		if m.pendingJumpPos > 0 {
			idx := origIdxForPos(total, m.pendingJumpPos)
			if idx >= 0 && idx < len(msg.items) {
				m.threadCursor = idx + 1
			} else {
				m.threadCursor = 0
			}
			m.pendingJumpPos = 0
		} else {
			m.threadCursor = 0
		}
		m.previewOffset = 0
		if len(msg.items) == 0 {
			m.status = "No comments yet."
		} else {
			hi := total - (msg.page-1)*defaultPerPage
			lo := hi - len(msg.items) + 1
			if lo < 1 {
				lo = 1
			}
			m.status = fmt.Sprintf("#%d–%d of %d · page %d/%d",
				hi, lo, total, msg.page, totalCommentPages(total))
		}
		m.refreshPreview()
		return m, nil

	case tea.KeyMsg:
		m.err = ""
		return m.handleKey(msg)
	}
	return m, nil
}

// ---------- key handling ----------

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if m.filtering {
		return m.keyFilter(msg, key)
	}

	// Vim-style count prefix — thread view only. Digits accumulate until a
	// command key consumes them (currently g/G).
	if m.mode == modeThread && len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		m.pendingCount += key
		return m, nil
	}

	switch key {
	case "ctrl+c", "q":
		return m, tea.Quit

	// Preview-pane scroll (matches user's fzf bindings).
	case "shift+up":
		if m.previewOffset > 0 {
			m.previewOffset--
		}
		return m, nil
	case "shift+down":
		m.previewOffset++
		m.clampPreviewOffset()
		return m, nil
	case "ctrl+b", "pgup":
		m.previewOffset -= max(1, m.bodyHeight())
		if m.previewOffset < 0 {
			m.previewOffset = 0
		}
		return m, nil
	case "ctrl+f", "pgdown", " ":
		m.previewOffset += max(1, m.bodyHeight())
		m.clampPreviewOffset()
		return m, nil

	case "r":
		m.status = "Reply not yet configured — see Phase 2."
		return m, nil
	}

	switch m.mode {
	case modeCategories:
		return m.keyCategories(key)
	case modeDiscussions:
		return m.keyDiscussions(key)
	case modeThread:
		return m.keyThread(key)
	}
	return m, nil
}

func (m model) keyFilter(msg tea.KeyMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.filtering = false
		m.filter = ""
		m.catCursor = 0
		m.discCursor = 0
		m.threadCursor = 0
	case "enter":
		m.filtering = false
	case "backspace":
		if n := len(m.filter); n > 0 {
			m.filter = m.filter[:n-1]
		}
	default:
		if len(msg.Runes) > 0 {
			m.filter += string(msg.Runes)
			m.catCursor = 0
			m.discCursor = 0
			// In thread mode, put the cursor on the first filtered comment
			// (if any) so the user lands on their match.
			if m.mode == modeThread {
				if len(m.filteredComments()) > 0 {
					m.threadCursor = 1
				} else {
					m.threadCursor = 0
				}
			}
		}
	}
	m.refreshPreview()
	return m, nil
}

func (m model) keyCategories(key string) (tea.Model, tea.Cmd) {
	items := m.filteredCategories()
	switch key {
	case "/":
		m.filtering = true
		m.filter = ""
		return m, nil
	case "j", "down":
		if m.catCursor < len(items)-1 {
			m.catCursor++
			m.previewOffset = 0
			m.refreshPreview()
		}
	case "k", "up":
		if m.catCursor > 0 {
			m.catCursor--
			m.previewOffset = 0
			m.refreshPreview()
		}
	case "g", "home":
		m.catCursor = 0
		m.previewOffset = 0
		m.refreshPreview()
	case "G", "end":
		m.catCursor = max(0, len(items)-1)
		m.previewOffset = 0
		m.refreshPreview()
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		idx := int(key[0] - '1')
		if idx < len(items) {
			m.catCursor = idx
			m.previewOffset = 0
			m.refreshPreview()
		}
	case "enter", "l", "right":
		if len(items) == 0 {
			return m, nil
		}
		cat := items[m.catCursor]
		m.currentCategory = &cat
		m.mode = modeDiscussions
		m.filter = ""
		m.discCursor = 0
		m.previewOffset = 0
		m.loading = true
		m.status = "Loading discussions…"
		return m, loadDiscussionsCmd(m.client, cat.CategoryID, 1)
	}
	return m, nil
}

func (m model) keyDiscussions(key string) (tea.Model, tea.Cmd) {
	items := m.filteredDiscussions()
	switch key {
	case "/":
		m.filtering = true
		m.filter = ""
		return m, nil
	case "esc", "h", "left":
		if m.filter != "" {
			m.filter = ""
			m.discCursor = 0
			m.refreshPreview()
			return m, nil
		}
		m.mode = modeCategories
		m.previewOffset = 0
		m.status = fmt.Sprintf("%d categories", len(m.categories))
		m.refreshPreview()
		return m, nil
	case "j", "down":
		if m.discCursor < len(items)-1 {
			m.discCursor++
			m.previewOffset = 0
			m.refreshPreview()
		}
	case "k", "up":
		if m.discCursor > 0 {
			m.discCursor--
			m.previewOffset = 0
			m.refreshPreview()
		}
	case "g", "home":
		m.discCursor = 0
		m.previewOffset = 0
		m.refreshPreview()
	case "G", "end":
		m.discCursor = max(0, len(items)-1)
		m.previewOffset = 0
		m.refreshPreview()
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		idx := int(key[0] - '1')
		if idx < len(items) {
			m.discCursor = idx
			m.previewOffset = 0
			m.refreshPreview()
		}
	case "n":
		if m.currentCategory != nil && len(m.discussions) > 0 {
			m.loading = true
			m.filter = ""
			m.status = "Loading next page…"
			return m, loadDiscussionsCmd(m.client, m.currentCategory.CategoryID, m.discPage+1)
		}
	case "p":
		if m.currentCategory != nil && m.discPage > 1 {
			m.loading = true
			m.filter = ""
			m.status = "Loading previous page…"
			return m, loadDiscussionsCmd(m.client, m.currentCategory.CategoryID, m.discPage-1)
		}
	case "enter", "l", "right":
		if len(items) == 0 {
			return m, nil
		}
		d := items[m.discCursor]
		m.currentDiscussion = &d
		m.comments = nil
		m.commentsPage = 1
		m.threadCursor = 0
		m.previewOffset = 0
		m.filter = ""
		m.mode = modeThread
		m.loading = true
		m.status = "Loading thread…"
		return m, loadCommentsCmd(m.client, d.DiscussionID, 1)
	}
	return m, nil
}

func (m model) keyThread(key string) (tea.Model, tea.Cmd) {
	// Read and clear any pending vim-style count prefix.
	count, _ := strconv.Atoi(m.pendingCount)
	m.pendingCount = ""

	// Rows in thread list: 0 = OP, 1..N = filteredComments.
	filtered := m.filteredComments()
	total := 1 + len(filtered)

	switch key {
	case "/":
		m.filtering = true
		m.filter = ""
		return m, nil
	case "esc", "h", "left":
		if m.filter != "" {
			m.filter = ""
			m.threadCursor = 0
			m.refreshPreview()
			return m, nil
		}
		m.mode = modeDiscussions
		m.previewOffset = 0
		m.status = fmt.Sprintf("page %d · %d discussions", m.discPage, len(m.discussions))
		m.refreshPreview()
		return m, nil
	case "j", "down":
		if m.threadCursor < total-1 {
			m.threadCursor++
			m.previewOffset = 0
			m.refreshPreview()
		}
	case "k", "up":
		if m.threadCursor > 0 {
			m.threadCursor--
			m.previewOffset = 0
			m.refreshPreview()
		}
	case "g", "home":
		if count > 0 {
			return m.jumpToCommentPos(count)
		}
		m.threadCursor = 0
		m.previewOffset = 0
		m.refreshPreview()
	case "G", "end":
		if count > 0 {
			return m.jumpToCommentPos(count)
		}
		m.threadCursor = max(0, total-1)
		m.previewOffset = 0
		m.refreshPreview()
	case "N":
		// Older page.
		if m.currentDiscussion == nil {
			return m, nil
		}
		pages := totalCommentPages(m.currentDiscussion.CountComments)
		if m.commentsPage >= pages {
			m.status = "Already on the oldest page."
			return m, nil
		}
		m.loading = true
		m.status = "Loading older comments…"
		return m, loadCommentsCmd(m.client, m.currentDiscussion.DiscussionID, m.commentsPage+1)
	case "P":
		if m.currentDiscussion == nil {
			return m, nil
		}
		if m.commentsPage <= 1 {
			m.status = "Already on the newest page."
			return m, nil
		}
		m.loading = true
		m.status = "Loading newer comments…"
		return m, loadCommentsCmd(m.client, m.currentDiscussion.DiscussionID, m.commentsPage-1)
	}
	return m, nil
}

// jumpToCommentPos moves the cursor to the row showing comment #pos. Clears
// any active filter so the comment is visible. If the comment lives on a
// different page, dispatches a load; the commentsMsg handler finishes the jump
// once the page arrives.
func (m model) jumpToCommentPos(pos int) (model, tea.Cmd) {
	if m.currentDiscussion == nil || pos < 1 {
		return m, nil
	}
	m.filter = ""
	total := m.currentDiscussion.CountComments
	if pos > total {
		m.status = fmt.Sprintf("#%d out of range (thread has %d comments)", pos, total)
		m.refreshPreview()
		return m, nil
	}
	targetPage := pageForPos(total, pos)
	if targetPage == m.commentsPage {
		idx := origIdxForPos(total, pos)
		if idx < len(m.comments) {
			m.threadCursor = idx + 1
			m.previewOffset = 0
			m.refreshPreview()
		}
		return m, nil
	}
	// Need to fetch the page first.
	m.pendingJumpPos = pos
	m.loading = true
	m.status = fmt.Sprintf("Fetching page %d to reach #%d…", targetPage, pos)
	return m, loadCommentsCmd(m.client, m.currentDiscussion.DiscussionID, targetPage)
}

func (m *model) clampPreviewOffset() {
	maxOff := max(0, len(m.previewLines)-m.bodyHeight())
	if m.previewOffset > maxOff {
		m.previewOffset = maxOff
	}
}

// ---------- filter helpers ----------

func (m model) filteredCategories() []Category {
	if m.filter == "" {
		return m.categories
	}
	needle := strings.ToLower(m.filter)
	out := make([]Category, 0, len(m.categories))
	for _, c := range m.categories {
		if strings.Contains(strings.ToLower(c.Name), needle) ||
			strings.Contains(strings.ToLower(c.Description), needle) {
			out = append(out, c)
		}
	}
	return out
}

func (m model) filteredDiscussions() []Discussion {
	if m.filter == "" {
		return m.discussions
	}
	needle := strings.ToLower(m.filter)
	out := make([]Discussion, 0, len(m.discussions))
	for _, d := range m.discussions {
		if strings.Contains(strings.ToLower(d.Name), needle) ||
			strings.Contains(strings.ToLower(d.InsertUser.Name), needle) {
			out = append(out, d)
		}
	}
	return out
}

type commentSlot struct {
	comment Comment
	origIdx int // index in the original m.comments slice (needed for position numbering)
}

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

func stripTags(s string) string { return htmlTagRe.ReplaceAllString(s, " ") }

// filteredComments returns the comments that match the active filter, paired
// with their original indices. With no filter active the full list is
// returned.
func (m model) filteredComments() []commentSlot {
	out := make([]commentSlot, 0, len(m.comments))
	if m.filter == "" {
		for i, c := range m.comments {
			out = append(out, commentSlot{c, i})
		}
		return out
	}
	needle := strings.ToLower(m.filter)
	for i, c := range m.comments {
		hay := strings.ToLower(c.InsertUser.Name + " " + stripTags(c.Body))
		if strings.Contains(hay, needle) {
			out = append(out, commentSlot{c, i})
		}
	}
	return out
}

// ---------- layout helpers ----------

func (m model) bodyHeight() int {
	h := m.height - 3 // top bar + footer + 1 slack
	if h < 5 {
		h = 20
	}
	return h
}

// paneWidths returns (left, right). right == 0 means the terminal is too
// narrow for a split — caller should fall back to list-only.
func (m model) paneWidths() (int, int) {
	w := m.width
	if w <= 0 {
		w = 120
	}
	if w < 80 {
		return w, 0
	}
	left := w * 2 / 5 // 40%
	if left < 30 {
		left = 30
	}
	if left > 60 {
		left = 60
	}
	right := w - left - 2 // 2-space gap
	if right < 20 {
		return w, 0
	}
	return left, right
}

// ---------- styles ----------

var (
	styleTopBar   = lipgloss.NewStyle().Background(lipgloss.Color("24")).Foreground(lipgloss.Color("231")).Bold(true)
	styleFooter   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleSelected = lipgloss.NewStyle().Background(lipgloss.Color("24")).Foreground(lipgloss.Color("231")).Bold(true)
	styleDim      = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleRule     = lipgloss.NewStyle().Foreground(lipgloss.Color("238"))
	styleMeta     = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	styleField    = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Bold(true)
	styleSubject  = lipgloss.NewStyle().Foreground(lipgloss.Color("229")).Bold(true)
	styleAuthor   = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	styleTime     = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleErr      = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	stylePin      = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	styleClosed   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleScore    = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))
)

// ---------- view ----------

func (m model) View() string {
	var b strings.Builder
	b.WriteString(m.topBar())
	b.WriteString("\n")
	b.WriteString(m.body())
	b.WriteString("\n")
	b.WriteString(m.footer())
	return b.String()
}

func (m model) topBar() string {
	w := m.width
	if w <= 0 {
		w = 120
	}
	var ctx string
	switch m.mode {
	case modeCategories:
		ctx = ""
	case modeDiscussions:
		if m.currentCategory != nil {
			ctx = m.currentCategory.Name
			if m.discPage > 1 {
				ctx += fmt.Sprintf(" (page %d)", m.discPage)
			}
		}
	case modeThread:
		if m.currentDiscussion != nil {
			ctx = m.currentDiscussion.Name
		}
	}
	title := forumName
	if ctx != "" {
		title = forumName + " - " + ctx
	}
	content := " " + truncate(title, w-2) + " "
	return styleTopBar.Width(w).Render(content)
}

func (m model) footer() string {
	if m.filtering {
		return styleFooter.Render("/" + m.filter + "▎  (enter to commit, esc to cancel)")
	}
	var hints string
	switch m.mode {
	case modeCategories:
		hints = "j/k select · enter open · / filter · shift-↑↓ / ctrl-f/b scroll preview · q quit"
	case modeDiscussions:
		hints = "j/k select · enter open · / filter · n/p page · shift-↑↓ / ctrl-f/b scroll · esc back · q quit"
	case modeThread:
		hints = "j/k select · NG jump · / search · N/P older/newer · shift-↑↓ / ctrl-f/b scroll · r reply · esc back · q quit"
	}
	status := m.status
	if m.filter != "" {
		status = fmt.Sprintf("/%s  (%s)", m.filter, status)
	}
	if m.loading {
		status = "Loading…"
	}
	if m.err != "" {
		status = styleErr.Render("Error: " + m.err)
	}
	line := status + "   " + styleFooter.Render(hints)
	return styleFooter.Render(line)
}

func (m model) body() string {
	if m.err != "" && m.loading {
		return styleErr.Render("Error: " + m.err)
	}
	list := m.renderListPane()
	leftW, rightW := m.paneWidths()
	h := m.bodyHeight()

	if rightW == 0 {
		// narrow: list only
		return padBox(list, leftW, h)
	}

	// Pad / clip preview to pane dimensions.
	preview := m.renderPreviewPane(rightW, h)
	left := padBox(list, leftW, h)
	right := padBox(preview, rightW, h)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right)
}

// padBox clips/pads content to exactly w cols × h rows.
func padBox(content string, w, h int) string {
	lines := strings.Split(content, "\n")
	// Clip
	if len(lines) > h {
		lines = lines[:h]
	}
	// Pad each line to width w (ansi-aware)
	for i, line := range lines {
		cw := ansi.StringWidth(line)
		if cw > w {
			lines[i] = ansi.Truncate(line, w, "")
		} else if cw < w {
			lines[i] = line + strings.Repeat(" ", w-cw)
		}
	}
	// Pad vertically
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines, "\n")
}

// ---------- left pane (list) ----------

func (m model) renderListPane() string {
	switch m.mode {
	case modeCategories:
		return m.renderCategoriesList()
	case modeDiscussions:
		return m.renderDiscussionsList()
	case modeThread:
		return m.renderThreadList()
	}
	return ""
}

func (m model) renderCategoriesList() string {
	items := m.filteredCategories()
	leftW, _ := m.paneWidths()
	if leftW == 0 {
		leftW = m.width
	}
	if len(items) == 0 {
		if m.loading {
			return styleDim.Render("Loading…")
		}
		if m.filter != "" {
			return styleDim.Render("No matches.")
		}
		return styleDim.Render("No categories.")
	}
	rows := m.bodyHeight()
	start, end := viewportWindow(m.catCursor, len(items), rows)
	var b strings.Builder
	for i := start; i < end; i++ {
		cat := items[i]
		row := fmt.Sprintf(" %-*s  %6d", leftW-12, truncate(cat.Name, leftW-12), cat.CountDiscussions)
		b.WriteString(renderRow(row, i == m.catCursor, leftW))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m model) renderDiscussionsList() string {
	items := m.filteredDiscussions()
	leftW, _ := m.paneWidths()
	if leftW == 0 {
		leftW = m.width
	}
	if len(items) == 0 {
		if m.loading {
			return styleDim.Render("Loading…")
		}
		if m.filter != "" {
			return styleDim.Render("No matches.")
		}
		return styleDim.Render("No discussions.")
	}
	rows := m.bodyHeight()
	start, end := viewportWindow(m.discCursor, len(items), rows)
	var b strings.Builder
	// columns: icon(2) author(14) time(5) count(5) title(rest)
	authorW := 14
	timeW := 5
	countW := 5
	fixed := 1 + 2 + 1 + authorW + 1 + timeW + 1 + countW + 1
	titleW := leftW - fixed
	if titleW < 8 {
		titleW = 8
	}
	for i := start; i < end; i++ {
		d := items[i]
		icon := "  "
		switch {
		case d.Pinned:
			icon = stylePin.Render("📌")
		case d.Closed:
			icon = styleClosed.Render("🔒")
		}
		author := styleAuthor.Render(fmt.Sprintf("%-*s", authorW, truncate(d.InsertUser.Name, authorW)))
		when := styleTime.Render(fmt.Sprintf("%-*s", timeW, truncate(humaneTime(d.DateLastComment), timeW)))
		cnt := styleMeta.Render(fmt.Sprintf("%4d↩", d.CountComments))
		title := truncate(d.Name, titleW)
		row := fmt.Sprintf(" %s %s %s %s %s", icon, author, when, cnt, title)
		b.WriteString(renderRow(row, i == m.discCursor, leftW))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m model) renderThreadList() string {
	leftW, _ := m.paneWidths()
	if leftW == 0 {
		leftW = m.width
	}
	if m.currentDiscussion == nil {
		return styleDim.Render("No thread.")
	}
	filtered := m.filteredComments()
	total := 1 + len(filtered)
	if total == 1 && m.loading {
		return styleDim.Render("Loading thread…")
	}
	if total == 1 && m.filter != "" {
		return styleDim.Render("No comments match filter (OP only).")
	}
	rows := m.bodyHeight()
	start, end := viewportWindow(m.threadCursor, total, rows)
	var b strings.Builder
	// #NNNN leaves room for 4-digit comment counts. Discussions with 10k+
	// replies are rare enough that overflow is acceptable.
	numW := 5
	authorW := 14
	timeW := 5
	fixed := 1 + numW + 1 + authorW + 1 + timeW + 2
	snippetW := leftW - fixed
	if snippetW < 10 {
		snippetW = 10
	}
	totalComments := m.currentDiscussion.CountComments
	for i := start; i < end; i++ {
		var row string
		if i == 0 {
			d := *m.currentDiscussion
			num := styleField.Render(fmt.Sprintf("%-*s", numW, "OP"))
			author := styleAuthor.Render(fmt.Sprintf("%-*s", authorW, truncate(d.InsertUser.Name, authorW)))
			when := styleTime.Render(fmt.Sprintf("%-*s", timeW, truncate(humaneTime(d.DateInserted), timeW)))
			snippet := truncate(firstLine(RenderHTML(stripDuplicateTitle(d.Body, d.Name), 240)), snippetW)
			row = fmt.Sprintf(" %s %s %s  %s", num, author, when, snippet)
		} else {
			slot := filtered[i-1]
			// Comments are fetched newest-first. On page P, origIdx i has
			// position = total - (P-1)*perPage - i.
			pageOffset := (m.commentsPage - 1) * defaultPerPage
			pos := totalComments - pageOffset - slot.origIdx
			if pos < 1 {
				pos = 1
			}
			num := styleField.Render(fmt.Sprintf("%-*s", numW, fmt.Sprintf("#%d", pos)))
			author := styleAuthor.Render(fmt.Sprintf("%-*s", authorW, truncate(slot.comment.InsertUser.Name, authorW)))
			when := styleTime.Render(fmt.Sprintf("%-*s", timeW, truncate(humaneTime(slot.comment.DateInserted), timeW)))
			snippet := truncate(firstLine(RenderHTML(slot.comment.Body, 240)), snippetW)
			row = fmt.Sprintf(" %s %s %s  %s", num, author, when, snippet)
		}
		b.WriteString(renderRow(row, i == m.threadCursor, leftW))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// renderRow highlights the row with a background if selected.
func renderRow(content string, selected bool, width int) string {
	if !selected {
		return content
	}
	// Pad content to width before applying background.
	cw := ansi.StringWidth(content)
	if cw < width {
		content = content + strings.Repeat(" ", width-cw)
	}
	return styleSelected.Render(ansi.Truncate(content, width, ""))
}

// firstLine returns the first non-empty line of s with whitespace normalised.
func firstLine(s string) string {
	s = ansi.Strip(s)
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

// ---------- right pane (preview) ----------

// refreshPreview rebuilds m.previewLines from the current selection and pane
// widths. Called on cursor movements, data arrivals, and resize events.
func (m *model) refreshPreview() {
	_, rightW := m.paneWidths()
	if rightW == 0 {
		m.previewLines = nil
		return
	}
	content := m.previewContent(rightW)
	m.previewLines = strings.Split(content, "\n")
	m.clampPreviewOffset()
}

// previewContent returns the current right-pane body (unscrolled).
func (m model) previewContent(width int) string {
	switch m.mode {
	case modeCategories:
		return m.previewCategory(width)
	case modeDiscussions:
		return m.previewDiscussion(width)
	case modeThread:
		return m.previewThread(width)
	}
	return ""
}

func (m model) previewCategory(width int) string {
	items := m.filteredCategories()
	if len(items) == 0 {
		return styleDim.Render("(nothing to preview)")
	}
	c := items[m.catCursor]
	var b strings.Builder
	b.WriteString(styleSubject.Render(c.Name))
	b.WriteString("\n")
	b.WriteString(styleRule.Render(strings.Repeat("─", width)))
	b.WriteString("\n\n")
	if c.Description != "" {
		b.WriteString(c.Description)
		b.WriteString("\n\n")
	}
	b.WriteString(styleField.Render("Discussions: "))
	b.WriteString(fmt.Sprintf("%d\n", c.CountDiscussions))
	b.WriteString(styleField.Render("Comments:    "))
	b.WriteString(fmt.Sprintf("%d\n", c.CountComments))
	return b.String()
}

func (m model) previewDiscussion(width int) string {
	items := m.filteredDiscussions()
	if len(items) == 0 {
		return styleDim.Render("(nothing to preview)")
	}
	d := items[m.discCursor]
	var b strings.Builder
	b.WriteString(styleField.Render("Subject: "))
	b.WriteString(styleSubject.Render(d.Name))
	b.WriteString("\n")
	b.WriteString(styleField.Render("From: "))
	b.WriteString(fmt.Sprintf("%s  %s  %d replies  %d views",
		d.InsertUser.Name,
		d.DateInserted.Format("2006-01-02 15:04"),
		d.CountComments, d.CountViews,
	))
	b.WriteString("\n")
	b.WriteString(styleRule.Render(strings.Repeat("─", width)))
	b.WriteString("\n")
	b.WriteString(RenderHTML(stripDuplicateTitle(d.Body, d.Name), width))
	return b.String()
}

func (m model) previewThread(width int) string {
	if m.currentDiscussion == nil {
		return styleDim.Render("(no thread)")
	}
	var b strings.Builder
	if m.threadCursor == 0 {
		d := *m.currentDiscussion
		b.WriteString(styleField.Render("Subject: "))
		b.WriteString(styleSubject.Render(d.Name))
		b.WriteString("\n")
		b.WriteString(styleField.Render("From: "))
		b.WriteString(fmt.Sprintf("%s  %s  %d replies  %d views",
			d.InsertUser.Name,
			d.DateInserted.Format("2006-01-02 15:04"),
			d.CountComments, d.CountViews,
		))
		b.WriteString("\n")
		b.WriteString(styleRule.Render(strings.Repeat("─", width)))
		b.WriteString("\n")
		b.WriteString(RenderHTML(stripDuplicateTitle(d.Body, d.Name), width))
		return b.String()
	}
	filtered := m.filteredComments()
	idx := m.threadCursor - 1
	if idx >= len(filtered) {
		return styleDim.Render("(out of range)")
	}
	slot := filtered[idx]
	c := slot.comment
	pageOffset := (m.commentsPage - 1) * defaultPerPage
	pos := m.currentDiscussion.CountComments - pageOffset - slot.origIdx
	if pos < 1 {
		pos = 1
	}
	b.WriteString(styleField.Render(fmt.Sprintf("#%d ", pos)))
	b.WriteString(styleAuthor.Render(c.InsertUser.Name))
	b.WriteString(styleDim.Render(" · " + c.DateInserted.Format("2006-01-02 15:04")))
	if c.Score != 0 {
		b.WriteString(styleScore.Render(fmt.Sprintf(" · score %d", c.Score)))
	}
	b.WriteString("\n")
	b.WriteString(styleRule.Render(strings.Repeat("─", width)))
	b.WriteString("\n")
	b.WriteString(RenderHTML(c.Body, width))
	return b.String()
}

// renderPreviewPane returns the visible window of the preview at the given
// offset, sized to w×h.
func (m model) renderPreviewPane(w, h int) string {
	if len(m.previewLines) == 0 {
		return styleDim.Render("(no preview)")
	}
	start := m.previewOffset
	if start >= len(m.previewLines) {
		start = len(m.previewLines) - 1
		if start < 0 {
			start = 0
		}
	}
	end := start + h
	if end > len(m.previewLines) {
		end = len(m.previewLines)
	}
	return strings.Join(m.previewLines[start:end], "\n")
}

// ---------- misc ----------

func viewportWindow(cursor, total, rows int) (int, int) {
	if total <= rows {
		return 0, total
	}
	start := cursor - rows/2
	if start < 0 {
		start = 0
	}
	end := start + rows
	if end > total {
		end = total
		start = end - rows
	}
	return start, end
}

func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= n {
		return s
	}
	return ansi.Truncate(s, n-1, "…")
}

func humaneTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return t.Format("02 Jan")
	}
}

// stripDuplicateTitle removes a leading <strong>TITLE</strong> from an HTML
// body when it matches the discussion title — common in PB's 'page' type
// discussions auto-posted from the main blog.
func stripDuplicateTitle(body, title string) string {
	if title == "" || body == "" {
		return body
	}
	escaped := regexp.QuoteMeta(title)
	re := regexp.MustCompile(`(?is)^\s*(<div[^>]*>\s*)?<strong>\s*` + escaped + `\s*</strong>\s*(<br[^>]*>|\s)*`)
	return re.ReplaceAllString(body, "$1")
}
