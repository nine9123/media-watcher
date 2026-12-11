package server

import (
	"sort"
	"strings"
	"unicode"

	"github.com/nine9123/media-watcher/internal/store"
)

// Bookmarks: a title for a moment in an item, listed on their own page and
// played from that moment.

const maxBookmarkTitle = 200 // characters

type bookmarkJSON struct {
	ID        string    `json:"id"`
	ItemID    string    `json:"item_id"`
	Position  float64   `json:"position"`
	Title     string    `json:"title"`
	CreatedAt float64   `json:"created_at"`
	Item      *ItemJSON `json:"item"` // null while the file is gone (unmounted share, moved file)
}

type bookmarksView struct {
	Bookmarks []bookmarkJSON `json:"bookmarks"`
}

// bookmarks lists every bookmark, newest first; with itemID, only that item's, in play order.
func bookmarks(d *store.Data, itemID string) bookmarksView {
	out := bookmarksView{Bookmarks: []bookmarkJSON{}}
	for _, b := range d.Bookmarks {
		if itemID != "" && b.ItemID != itemID {
			continue
		}
		j := bookmarkJSON{ID: b.ID, ItemID: b.ItemID, Position: b.Position, Title: b.Title, CreatedAt: b.CreatedAt}
		if it, ok := d.Items[b.ItemID]; ok {
			ij := itemJSON(d, it)
			j.Item = &ij
		}
		out.Bookmarks = append(out.Bookmarks, j)
	}
	bs := out.Bookmarks
	sort.Slice(bs, func(i, j int) bool {
		if itemID != "" && bs[i].Position != bs[j].Position {
			return bs[i].Position < bs[j].Position
		}
		if bs[i].CreatedAt != bs[j].CreatedAt {
			return bs[i].CreatedAt > bs[j].CreatedAt
		}
		return bs[i].ID < bs[j].ID
	})
	return out
}

// cleanTitle trims a bookmark title, drops control characters (newlines
// included) and cuts it to maxBookmarkTitle characters.
func cleanTitle(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxBookmarkTitle {
		s = strings.TrimSpace(string(r[:maxBookmarkTitle]))
	}
	return s
}

func (a *App) apiAddBookmark(rq *request) error {
	it, err := a.getItem(rq.groups[0])
	if err != nil {
		return err
	}
	b, err := rq.bodyJSON()
	if err != nil {
		return err
	}
	pos, ok := toFloat(b["position"])
	if !ok || pos < 0 {
		return fail(400, "position must be a number of seconds")
	}
	if it.Duration != nil && *it.Duration > 0 && pos > *it.Duration {
		pos = *it.Duration
	}
	title := ""
	switch v := b["title"].(type) {
	case nil:
	case string:
		title = cleanTitle(v)
	default:
		return fail(400, "title must be a string")
	}
	bm, err := a.DB.AddBookmark(store.Bookmark{ItemID: it.ID, Position: pos, Title: title, CreatedAt: now()})
	if err != nil {
		return err
	}
	return rq.json(bookmarkJSON{ID: bm.ID, ItemID: bm.ItemID, Position: bm.Position, Title: bm.Title, CreatedAt: bm.CreatedAt})
}

func init() {
	handle("GET", `/api/bookmarks`, true, func(a *App, rq *request) error {
		item := rq.q("item")
		if strings.Trim(item, "0123456789abcdef") != "" {
			return fail(400, "item must be an item id")
		}
		return a.view(rq, "-"+item, func(d *store.Data) (any, error) { return bookmarks(d, item), nil })
	})
	handle("POST", `/api/items/([0-9a-f]+)/bookmarks`, true, (*App).apiAddBookmark)
	handle("POST", `/api/bookmarks/([0-9a-f]+)/delete`, true, func(a *App, rq *request) error {
		ok, err := a.DB.DeleteBookmark(rq.groups[0])
		if err != nil {
			return err
		}
		if !ok {
			return fail(404, "no such bookmark")
		}
		return rq.json(map[string]bool{"ok": true})
	})
}
