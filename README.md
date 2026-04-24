# pb-tui

A Mutt-style terminal client for the [Political Betting](https://www1.politicalbetting.com/) forum (Vanilla-powered at `vf.politicalbetting.com`).

For people who'd rather not scroll the web UI.

## Status

Phase 1 is implemented: anonymous browsing of categories, discussions, and threads.

Phase 2 (authenticated replies via browser-cookie import) and Phase 3 (image uploads at 280px) are tracked in `ait` and not yet built.

## Requirements

- Go 1.24 or newer
- A terminal that supports 256 colours (most do)

## Running

```bash
go run .
```

Or build once:

```bash
go build -o pb-tui .
./pb-tui
```

## Keybindings

Every view is a split pane: list on the left, preview of the selected item on the right. Your eyes live on the left; `j`/`k` drives everything.

### List (works in all views)

| Key | Action |
|-----|--------|
| `j` / `↓` | Next item |
| `k` / `↑` | Previous item |
| `g` / `G` | Top / bottom |
| `1`–`9`   | Jump to item 1–9 |
| `/`       | Filter (incremental, case-insensitive) |
| `Enter` / `l` / `→` | Drill in |
| `Esc` / `h` / `←` | Back (or clear filter first) |
| `q`, `Ctrl+C` | Quit |

### Preview pane (right side)

Bindings match fzf's `preview-*` defaults so they match the muscle memory.

| Key | Action |
|-----|--------|
| `Shift+↑` / `Shift+↓` | Scroll preview one line |
| `Ctrl+F` / `PgDn` / `Space` | Preview page down |
| `Ctrl+B` / `PgUp` | Preview page up |

### View-specific

| View | Keys |
|------|------|
| Discussions | `n` / `p` — next / previous page |
| Thread | `r` — reply (stub until Phase 2) |
| Thread | `N` / `P` — load older / newer page of comments (30 at a time) |
| Thread | `NG` — vim-style: type a number then `G` to jump to comment `#N` (e.g. `491G`). Auto-loads the right page if needed. |
| Thread | `/` — search comments by author or body text |

### Filter mode (after `/`)

| Key | Action |
|-----|--------|
| Any rune | Append to filter |
| `Backspace` | Delete last char |
| `Enter` | Commit filter (stay filtered, return to list nav) |
| `Esc`   | Cancel and clear |

## Testing

```bash
go test ./...                            # unit tests (fast, no network)
PBTUI_LIVE=1 go test -run TestLiveAPI -v  # live API smoke test against PB
```

## Layout

Flat `package main`, per the project's Go conventions:

| File | Purpose |
|------|---------|
| `main.go`     | Entrypoint, Bubble Tea program |
| `ui.go`       | TUI model, update, view, keybindings |
| `api.go`      | Vanilla v2 HTTP client |
| `types.go`    | Category / Discussion / Comment / User |
| `render.go`   | HTML → styled terminal text |
| `*_test.go`   | Unit + live tests |
| `tests/fixtures/` | Captured JSON from live API for tests |

## Roadmap

Tracked in `ait` — run `ait list --tree` for the current state. In short:

1. **Phase 1 (done)** — read-only reader.
2. **Phase 2** — authenticated replies via a browser session cookie copied into `~/.config/pb/config.yaml`.
3. **Phase 3** — image upload with 280px resize.
