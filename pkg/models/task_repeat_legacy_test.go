// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package models

import (
	"encoding/json"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLegacyRepeatOf(t *testing.T) {
	// A Monday.
	due := time.Date(2027, 1, 4, 7, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		rule        string
		fromCurrent bool
		due         time.Time
		after, mode int64
	}{
		{rule: "", due: due},
		{rule: "FREQ=DAILY", due: due, after: 86400},
		{rule: "FREQ=DAILY;INTERVAL=3", fromCurrent: true, due: due, after: 3 * 86400, mode: 2},
		{rule: "FREQ=WEEKLY;INTERVAL=2", due: due, after: 2 * 604800},
		{rule: "FREQ=HOURLY;INTERVAL=5", due: due, after: 5 * 3600},
		{rule: "FREQ=WEEKLY;BYDAY=MO", due: due, after: 604800},
		{rule: "FREQ=WEEKLY;BYDAY=TU", due: due},
		{rule: "FREQ=WEEKLY;BYDAY=MO"},
		{rule: "FREQ=WEEKLY;BYDAY=MO,TU,FR", due: due},
		{rule: "FREQ=MONTHLY", due: due, mode: 1},
		{rule: "FREQ=MONTHLY;INTERVAL=1;BYMONTHDAY=28,29,30,31;BYSETPOS=-1", due: due, mode: 1},
		{rule: "FREQ=MONTHLY", fromCurrent: true, due: due},
		{rule: "FREQ=MONTHLY;INTERVAL=2", due: due},
		{rule: "FREQ=MONTHLY;BYDAY=1SA", due: due},
		{rule: "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1", due: due},
		{rule: "FREQ=YEARLY", due: due},
		{rule: "FREQ=DAILY;COUNT=3", due: due},
		{rule: "FREQ=DAILY;UNTIL=20300101T000000Z", due: due},
		{rule: "FREQ=DAILY;BYHOUR=9", due: due},
		{rule: "nonsense", due: due},
	} {
		after, mode := legacyRepeatOf(tc.rule, tc.fromCurrent, tc.due)
		assert.Equal(t, []int64{tc.after, tc.mode}, []int64{after, mode}, "%s from current %t", tc.rule, tc.fromCurrent)
	}
}

func TestTaskReadCarriesLegacyRepeat(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	_, err := s.ID(1).Cols("repeats").Update(&Task{Repeats: "FREQ=DAILY;INTERVAL=2"})
	require.NoError(t, err)

	task := &Task{ID: 1}
	require.NoError(t, task.ReadOne(s, &user.User{ID: 1}))
	out, err := json.Marshal(task)
	require.NoError(t, err)
	assert.Contains(t, string(out), `"repeat_after":172800,"repeat_mode":0`)

	found, err := GetTasksSimpleByIDs(s, []int64{1, 2})
	require.NoError(t, err)
	out, err = json.Marshal(found)
	require.NoError(t, err)
	assert.Contains(t, string(out), `"repeat_after":172800`)
	assert.Contains(t, string(out), `"repeat_after":0,"repeat_mode":0`)
}

func TestLegacyRepeatFieldsAreNotFilterable(t *testing.T) {
	for _, field := range []string{"repeat_after", "repeat_mode"} {
		_, _, err := getNativeValueForTaskField(field, taskFilterComparatorGreater, "0", time.UTC, nil)
		require.ErrorAs(t, err, &ErrInvalidTaskField{}, field)
	}
}
