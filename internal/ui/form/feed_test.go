// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package form // import "miniflux.app/v2/internal/ui/form"

import (
	"testing"

	"miniflux.app/v2/internal/model"
)

func TestFeedFormEntryRetentionRequestValue(t *testing.T) {
	testCases := []struct {
		mode     string
		days     int
		expected int
	}{
		{mode: "", days: 30, expected: model.EntryRetentionFollowGlobal},
		{mode: EntryRetentionModeGlobal, days: 30, expected: model.EntryRetentionFollowGlobal},
		{mode: EntryRetentionModeForever, days: 30, expected: model.EntryRetentionForever},
		{mode: EntryRetentionModeCustom, days: 30, expected: 30},
	}

	for _, tc := range testCases {
		f := FeedForm{EntryRetentionMode: tc.mode, EntryRetentionDays: tc.days}
		if got := f.EntryRetentionRequestValue(); got != tc.expected {
			t.Errorf(`mode=%q days=%d: expected %d, got %d`, tc.mode, tc.days, tc.expected, got)
		}
	}
}

func TestFeedFormCustomEntryRetentionBelowOneDayIsOutOfRange(t *testing.T) {
	for _, days := range []int{0, -1} {
		f := FeedForm{EntryRetentionMode: EntryRetentionModeCustom, EntryRetentionDays: days}
		if got := f.EntryRetentionRequestValue(); got >= model.EntryRetentionFollowGlobal {
			t.Errorf(`days=%d: expected a value the validator rejects, got %d`, days, got)
		}
	}
}

func TestNewEntryRetentionFields(t *testing.T) {
	testCases := []struct {
		days         *int
		expectedMode string
		expectedDays int
	}{
		{days: nil, expectedMode: EntryRetentionModeGlobal, expectedDays: 0},
		{days: new(0), expectedMode: EntryRetentionModeForever, expectedDays: 0},
		{days: new(45), expectedMode: EntryRetentionModeCustom, expectedDays: 45},
	}

	for _, tc := range testCases {
		mode, days := NewEntryRetentionFields(tc.days)
		if mode != tc.expectedMode || days != tc.expectedDays {
			t.Errorf(`Expected (%q, %d), got (%q, %d)`, tc.expectedMode, tc.expectedDays, mode, days)
		}
	}
}

func TestFeedFormMergeEntryRetention(t *testing.T) {
	feed := &model.Feed{Category: &model.Category{}, EntryRetentionDays: new(30)}

	FeedForm{EntryRetentionMode: EntryRetentionModeGlobal}.Merge(feed)
	if feed.EntryRetentionDays != nil {
		t.Fatalf(`Expected no retention period, got %d`, *feed.EntryRetentionDays)
	}

	FeedForm{EntryRetentionMode: EntryRetentionModeForever}.Merge(feed)
	if feed.EntryRetentionDays == nil || *feed.EntryRetentionDays != 0 {
		t.Fatalf(`Expected to keep entries forever, got %v`, feed.EntryRetentionDays)
	}

	FeedForm{EntryRetentionMode: EntryRetentionModeCustom, EntryRetentionDays: 7}.Merge(feed)
	if feed.EntryRetentionDays == nil || *feed.EntryRetentionDays != 7 {
		t.Fatalf(`Expected a retention period of 7 days, got %v`, feed.EntryRetentionDays)
	}
}
