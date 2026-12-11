package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
)

// Bookmark is a named moment in an item. Like watch progress it is keyed to
// the item id, so it survives a cache wipe and outlives the file while a
// library is unmounted.
type Bookmark struct {
	ID        string  `json:"id"`
	ItemID    string  `json:"item_id"`
	Position  float64 `json:"position"`
	Title     string  `json:"title"`
	CreatedAt float64 `json:"created_at"`
}

// Bookmarks are user data, kept next to progress.jsonl in CONFIG_DIR. There
// are few of them and they change rarely, so the whole file is rewritten
// on every change.
const bookmarksFile = "bookmarks.json"

func (s *Store) loadBookmarks() error {
	raw, err := os.ReadFile(s.bookmarksPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var list []*Bookmark
	if err := json.Unmarshal(raw, &list); err != nil {
		// Not disposable like library.json: refuse to start rather than
		// overwrite it with an empty list on the next change.
		return fmt.Errorf("reading %s: %w", s.bookmarksPath, err)
	}
	for _, b := range list {
		if b != nil && b.ID != "" {
			s.data.Bookmarks[b.ID] = b
		}
	}
	return nil
}

// writeBookmarksLocked writes every bookmark. Caller holds bookmarkMu and
// must not hold mu.
func (s *Store) writeBookmarksLocked() error {
	s.mu.RLock()
	list := make([]*Bookmark, 0, len(s.data.Bookmarks))
	for _, b := range s.data.Bookmarks {
		list = append(list, b)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].CreatedAt != list[j].CreatedAt {
			return list[i].CreatedAt < list[j].CreatedAt
		}
		return list[i].ID < list[j].ID
	})
	raw, err := json.MarshalIndent(list, "", " ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	return writeAtomic(s.bookmarksPath, raw)
}

// AddBookmark stores b with a new id and returns it.
func (s *Store) AddBookmark(b Bookmark) (Bookmark, error) {
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return b, err
	}
	b.ID = hex.EncodeToString(id[:])
	s.bookmarkMu.Lock()
	defer s.bookmarkMu.Unlock()
	s.mu.Lock()
	c := b
	s.data.Bookmarks[b.ID] = &c
	s.generation.Add(1)
	s.mu.Unlock()
	if err := s.writeBookmarksLocked(); err != nil {
		s.mu.Lock()
		delete(s.data.Bookmarks, b.ID)
		s.generation.Add(1)
		s.mu.Unlock()
		return b, fmt.Errorf("writing %s: %w", s.bookmarksPath, err)
	}
	return b, nil
}

// DeleteBookmark removes a bookmark; false when there is no such bookmark.
func (s *Store) DeleteBookmark(id string) (bool, error) {
	s.bookmarkMu.Lock()
	defer s.bookmarkMu.Unlock()
	s.mu.Lock()
	old, ok := s.data.Bookmarks[id]
	if ok {
		delete(s.data.Bookmarks, id)
		s.generation.Add(1)
	}
	s.mu.Unlock()
	if !ok {
		return false, nil
	}
	if err := s.writeBookmarksLocked(); err != nil {
		s.mu.Lock()
		s.data.Bookmarks[id] = old
		s.generation.Add(1)
		s.mu.Unlock()
		return false, fmt.Errorf("writing %s: %w", s.bookmarksPath, err)
	}
	return true, nil
}
