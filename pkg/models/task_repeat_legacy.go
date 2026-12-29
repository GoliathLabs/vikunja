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
	"slices"
	"time"

	"code.vikunja.io/api/pkg/config"

	"github.com/danielgtaylor/huma/v2"
	"github.com/kentonium3/rrule-go"
)

// repeat_after and repeat_mode are the recurrence fields of the pre-RRULE API, which the official
// apps still read and write. They are never stored: reads derive them from the stored rule.

// LegacyRepeatValue is repeat_after or repeat_mode. It marshals as a number.
type LegacyRepeatValue struct {
	Value int64
	Sent  bool // a decoded request or file carried the field
}

// MarshalJSON implements json.Marshaler.
func (v LegacyRepeatValue) MarshalJSON() ([]byte, error) {
	return json.Marshal(v.Value)
}

// UnmarshalJSON implements json.Unmarshaler. null is the same as absent.
func (v *LegacyRepeatValue) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	v.Sent = true
	return json.Unmarshal(data, &v.Value)
}

// Schema implements huma.SchemaProvider.
func (LegacyRepeatValue) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{Type: huma.TypeInteger, Format: "int64"}
}

const (
	legacyRepeatModeDefault         = 0
	legacyRepeatModeMonth           = 1
	legacyRepeatModeFromCurrentDate = 2

	// maxLegacyRepeatAfter is upstream's cap on repeat_after: ten years.
	maxLegacyRepeatAfter = 10 * 365 * 24 * 3600
)

var legacySecondsPerFreq = map[rrule.Frequency]int64{
	rrule.WEEKLY:   7 * 24 * 3600,
	rrule.DAILY:    24 * 3600,
	rrule.HOURLY:   3600,
	rrule.MINUTELY: 60,
	rrule.SECONDLY: 1,
}

// legacyRepeatOf returns the repeat_after/repeat_mode pair which means the same as rule, or 0, 0
// when there is none. It must only depend on its arguments: a write compares against it.
func legacyRepeatOf(rule string, fromCurrentDate bool, due time.Time) (after, mode int64) {
	if rule == "" {
		return 0, legacyRepeatModeDefault
	}
	opt, err := parseRuleText(rule)
	if err != nil || opt.Count != 0 || !opt.Until.IsZero() || !opt.Dtstart.IsZero() ||
		len(opt.Bymonth)+len(opt.Byyearday)+len(opt.Byweekno)+len(opt.Byhour)+
			len(opt.Byminute)+len(opt.Bysecond)+len(opt.Byeaster) != 0 {
		return 0, legacyRepeatModeDefault
	}
	interval := int64(max(opt.Interval, 1))

	if opt.Freq == rrule.MONTHLY {
		plain := len(opt.Byweekday)+len(opt.Bymonthday)+len(opt.Bysetpos) == 0
		if interval == 1 && !fromCurrentDate && (plain || isLegacyMonthEnd(opt)) {
			return 0, legacyRepeatModeMonth
		}
		return 0, legacyRepeatModeDefault
	}

	unit, ok := legacySecondsPerFreq[opt.Freq]
	if !ok || len(opt.Bymonthday)+len(opt.Bysetpos) != 0 || interval > maxIntervalByHorizon[opt.Freq] {
		return 0, legacyRepeatModeDefault
	}
	if len(opt.Byweekday) != 0 {
		// Weekly on the due date's own weekday is a plain interval.
		if opt.Freq != rrule.WEEKLY || len(opt.Byweekday) != 1 || opt.Byweekday[0].N() != 0 || due.IsZero() ||
			(int(due.In(config.GetTimeZone()).Weekday())+6)%7 != opt.Byweekday[0].Day() {
			return 0, legacyRepeatModeDefault
		}
	}
	if fromCurrentDate {
		return interval * unit, legacyRepeatModeFromCurrentDate
	}
	return interval * unit, legacyRepeatModeDefault
}

// isLegacyMonthEnd reports the monthly rule the legacy conversion writes for a due day of 29 to 31.
func isLegacyMonthEnd(opt *rrule.ROption) bool {
	days := sortedInts(opt.Bymonthday)
	return len(opt.Byweekday) == 0 && slices.Equal(opt.Bysetpos, []int{-1}) && len(days) >= 2 && len(days) <= 4 &&
		slices.Equal(days, []int{28, 29, 30, 31}[:len(days)])
}

// populateRepeat fills the recurrence fields of a response from the stored rule.
func (t *Task) populateRepeat() {
	t.Repeat = taskRepeatFromRRule(t.Repeats)
	t.setLegacyRepeat()
}

func (t *Task) setLegacyRepeat() {
	after, mode := legacyRepeatOf(t.Repeats, t.RepeatsFromCurrentDate, t.DueDate)
	t.RepeatAfter = LegacyRepeatValue{Value: after}
	t.RepeatMode = LegacyRepeatValue{Value: mode}
}

// AfterLoad derives the legacy fields of every task read from the database. Values a request
// carried are left alone.
func (t *Task) AfterLoad() {
	if !t.RepeatAfter.Sent && !t.RepeatMode.Sent {
		t.setLegacyRepeat()
	}
}
