// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package form // import "miniflux.app/v2/internal/ui/form"

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"miniflux.app/v2/internal/model"
)

func TestFeedFormEntryRetentionRequestValue(t *testing.T) {
	testCases := []struct {
		days     string
		expected int
	}{
		{days: "", expected: model.EntryRetentionFollowGlobal},
		{days: "0", expected: model.EntryRetentionForever},
		{days: "30", expected: 30},
	}

	for _, tc := range testCases {
		f := FeedForm{EntryRetentionDays: tc.days}
		if got := f.EntryRetentionRequestValue(); got != tc.expected {
			t.Errorf(`days=%q: expected %d, got %d`, tc.days, tc.expected, got)
		}
	}
}

func TestFeedFormInvalidEntryRetentionIsOutOfRange(t *testing.T) {
	for _, days := range []string{"-1", "-5", "1.5", "abc"} {
		f := FeedForm{EntryRetentionDays: days}
		if got := f.EntryRetentionRequestValue(); got >= model.EntryRetentionFollowGlobal {
			t.Errorf(`days=%q: expected a value the validator rejects, got %d`, days, got)
		}
	}
}

func TestFormatEntryRetentionDays(t *testing.T) {
	testCases := []struct {
		days     *int
		expected string
	}{
		{days: nil, expected: ""},
		{days: new(0), expected: "0"},
		{days: new(45), expected: "45"},
	}

	for _, tc := range testCases {
		if got := FormatEntryRetentionDays(tc.days); got != tc.expected {
			t.Errorf(`Expected %q, got %q`, tc.expected, got)
		}
	}
}

func TestNewFeedFormTrimsEntryRetentionDays(t *testing.T) {
	r := httptest.NewRequest("POST", "/", strings.NewReader(url.Values{"entry_retention_days": {" 0 "}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if got := NewFeedForm(r).EntryRetentionDays; got != "0" {
		t.Fatalf(`Expected "0", got %q`, got)
	}
}

func TestFeedFormMergeEntryRetention(t *testing.T) {
	feed := &model.Feed{Category: &model.Category{}, EntryRetentionDays: new(30)}

	FeedForm{EntryRetentionDays: ""}.Merge(feed)
	if feed.EntryRetentionDays != nil {
		t.Fatalf(`Expected no retention period, got %d`, *feed.EntryRetentionDays)
	}

	FeedForm{EntryRetentionDays: "0"}.Merge(feed)
	if feed.EntryRetentionDays == nil || *feed.EntryRetentionDays != 0 {
		t.Fatalf(`Expected to keep entries forever, got %v`, feed.EntryRetentionDays)
	}

	FeedForm{EntryRetentionDays: "7"}.Merge(feed)
	if feed.EntryRetentionDays == nil || *feed.EntryRetentionDays != 7 {
		t.Fatalf(`Expected a retention period of 7 days, got %v`, feed.EntryRetentionDays)
	}
}

func TestNewFeedFormFavorite(t *testing.T) {
	testCases := []struct {
		name     string
		values   url.Values
		expected bool
	}{
		{name: "checked", values: url.Values{"favorite": {"1"}}, expected: true},
		{name: "unchecked", values: url.Values{}, expected: false},
		{name: "other value", values: url.Values{"favorite": {"0"}}, expected: false},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/", strings.NewReader(tc.values.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

			if got := NewFeedForm(r).Favorite; got != tc.expected {
				t.Fatalf(`Expected favorite=%v, got %v`, tc.expected, got)
			}
		})
	}
}

func TestFeedFormMergeFavorite(t *testing.T) {
	feed := &model.Feed{Category: &model.Category{}}

	FeedForm{Favorite: true}.Merge(feed)
	if !feed.Favorite {
		t.Fatal(`Expected feed.Favorite to be true`)
	}

	FeedForm{Favorite: false}.Merge(feed)
	if feed.Favorite {
		t.Fatal(`Expected feed.Favorite to be false`)
	}
}
