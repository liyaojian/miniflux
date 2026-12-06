// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package storage

import (
	"slices"
	"testing"
	"time"

	"miniflux.app/v2/internal/model"
)

func newEntryRetentionTestStorage(t *testing.T) *Storage {
	t.Helper()

	db := openTestDatabase(t)

	// Keep temporary tables on the same connection and leave the database unchanged.
	db.SetMaxOpenConns(1)
	_, err := db.Exec(`
		CREATE TEMP TABLE users (LIKE users INCLUDING DEFAULTS);
		CREATE TEMP TABLE categories (LIKE categories INCLUDING DEFAULTS);
		CREATE TEMP TABLE feeds (LIKE feeds INCLUDING DEFAULTS);
		CREATE TEMP TABLE entries (LIKE entries INCLUDING DEFAULTS);
		CREATE TEMP TABLE entry_tombstones (LIKE entry_tombstones INCLUDING DEFAULTS INCLUDING INDEXES);

		INSERT INTO users (id, username) VALUES (1, 'entry-retention-user');
		INSERT INTO categories (id, user_id, title) VALUES (10, 1, 'Category');
		INSERT INTO feeds (id, user_id, category_id, title, feed_url, site_url, entry_retention_days) VALUES
			(11, 1, 10, 'Global feed', 'https://example.org/11', 'https://example.org', NULL),
			(12, 1, 10, 'Forever feed', 'https://example.org/12', 'https://example.org', 0),
			(13, 1, 10, 'Ten days feed', 'https://example.org/13', 'https://example.org', 10),
			(14, 1, 10, 'Long feed', 'https://example.org/14', 'https://example.org', 365);

		-- Entry IDs are feed ID * 10 + n.
		INSERT INTO entries (id, user_id, feed_id, hash, title, url, content, status, starred, share_code,
			published_at, created_at, changed_at) VALUES
			(111, 1, 11, '111', 'Old read', 'https://example.org/111', '', 'read', false, '', now(), now() - interval '100 days', now()),
			(112, 1, 11, '112', 'Old unread', 'https://example.org/112', '', 'unread', false, '', now(), now() - interval '100 days', now()),
			(121, 1, 12, '121', 'Old read', 'https://example.org/121', '', 'read', false, '', now(), now() - interval '100 days', now()),
			(122, 1, 12, '122', 'Old unread', 'https://example.org/122', '', 'unread', false, '', now(), now() - interval '100 days', now()),
			(131, 1, 13, '131', 'Old read', 'https://example.org/131', '', 'read', false, '', now(), now() - interval '20 days', now()),
			(132, 1, 13, '132', 'Old unread', 'https://example.org/132', '', 'unread', false, '', now(), now() - interval '20 days', now()),
			(133, 1, 13, '133', 'Recent', 'https://example.org/133', '', 'read', false, '', now(), now() - interval '5 days', now()),
			(134, 1, 13, '134', 'Old starred', 'https://example.org/134', '', 'read', true, '', now(), now() - interval '20 days', now()),
			(135, 1, 13, '135', 'Old shared', 'https://example.org/135', '', 'read', false, 'share', now(), now() - interval '20 days', now()),
			(141, 1, 14, '141', 'Old read', 'https://example.org/141', '', 'read', false, '', now(), now() - interval '100 days', now());
	`)
	if err != nil {
		t.Fatal(err)
	}

	return NewStorage(db)
}

func remainingEntryIDs(t *testing.T, store *Storage) []int64 {
	t.Helper()

	rows, err := store.db.Query(`SELECT id FROM entries ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestArchiveEntriesSkipsFeedsWithOwnRetention(t *testing.T) {
	store := newEntryRetentionTestStorage(t)

	for _, status := range []string{model.EntryStatusRead, model.EntryStatusUnread} {
		if _, err := store.ArchiveEntries(status, 30*24*time.Hour, 100); err != nil {
			t.Fatal(err)
		}
	}

	// Only the entries of the feed following the global settings are removed.
	expected := []int64{121, 122, 131, 132, 133, 134, 135, 141}
	if got := remainingEntryIDs(t, store); !slices.Equal(got, expected) {
		t.Fatalf(`Expected entries %v, got %v`, expected, got)
	}
}

func TestArchiveEntriesByFeedRetention(t *testing.T) {
	store := newEntryRetentionTestStorage(t)

	count, err := store.ArchiveEntriesByFeedRetention(100)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Errorf(`Expected 2 archived entries, got %d`, count)
	}

	// Old read and unread entries of the ten days feed are removed; feeds following
	// the global settings or keeping entries forever, recent, starred and shared entries are kept.
	expected := []int64{111, 112, 121, 122, 133, 134, 135, 141}
	if got := remainingEntryIDs(t, store); !slices.Equal(got, expected) {
		t.Fatalf(`Expected entries %v, got %v`, expected, got)
	}

	var tombstones int
	if err := store.db.QueryRow(`SELECT count(*) FROM entry_tombstones WHERE feed_id=13 AND hash IN ('131', '132')`).Scan(&tombstones); err != nil {
		t.Fatal(err)
	}
	if tombstones != 2 {
		t.Errorf(`Expected 2 tombstones, got %d`, tombstones)
	}
}

func TestArchiveEntriesByFeedRetentionHonorsLimit(t *testing.T) {
	store := newEntryRetentionTestStorage(t)

	if _, err := store.ArchiveEntriesByFeedRetention(1); err != nil {
		t.Fatal(err)
	}
	if got := len(remainingEntryIDs(t, store)); got != 9 {
		t.Fatalf(`Expected 9 entries after archiving one entry, got %d`, got)
	}
}

func TestFeedEntryRetentionDaysRoundTrip(t *testing.T) {
	store := newEntryRetentionTestStorage(t)

	if _, err := store.db.Exec(`
		CREATE TEMP TABLE feed_icons (LIKE feed_icons INCLUDING DEFAULTS);
		CREATE TEMP TABLE icons (LIKE icons INCLUDING DEFAULTS);
	`); err != nil {
		t.Fatal(err)
	}

	for feedID, expected := range map[int64]*int{11: nil, 12: new(0), 13: new(10)} {
		feed, err := store.FeedByID(1, feedID)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case expected == nil && feed.EntryRetentionDays != nil:
			t.Errorf(`Feed %d: expected no retention period, got %d`, feedID, *feed.EntryRetentionDays)
		case expected != nil && (feed.EntryRetentionDays == nil || *feed.EntryRetentionDays != *expected):
			t.Errorf(`Feed %d: expected a retention period of %d, got %v`, feedID, *expected, feed.EntryRetentionDays)
		}
	}

	feed, err := store.FeedByID(1, 11)
	if err != nil {
		t.Fatal(err)
	}
	feed.EntryRetentionDays = new(42)
	if err := store.UpdateFeed(feed); err != nil {
		t.Fatal(err)
	}

	feed, err = store.FeedByID(1, 11)
	if err != nil {
		t.Fatal(err)
	}
	if feed.EntryRetentionDays == nil || *feed.EntryRetentionDays != 42 {
		t.Fatalf(`Expected a retention period of 42 days, got %v`, feed.EntryRetentionDays)
	}

	feed.EntryRetentionDays = nil
	if err := store.UpdateFeed(feed); err != nil {
		t.Fatal(err)
	}

	feed, err = store.FeedByID(1, 11)
	if err != nil {
		t.Fatal(err)
	}
	if feed.EntryRetentionDays != nil {
		t.Fatalf(`Expected no retention period, got %d`, *feed.EntryRetentionDays)
	}
}
