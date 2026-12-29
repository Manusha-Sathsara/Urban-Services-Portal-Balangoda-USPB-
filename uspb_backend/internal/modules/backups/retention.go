package backups

import (
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
)

const preRestoreProtectionDuration = 7 * 24 * time.Hour

// PlanRetentionPruning computes which local verified backups may be pruned under a
// Grandfather-Father-Son (GFS) policy evaluated in Asia/Colombo time.
//
// Invariants enforced:
//   - Only local, non-deleted, VERIFIED/RESTORED records are eligible; RUNNING and FAILED rows are untouched.
//   - At least max(1, s.MinKeep) newest eligible backups are always protected.
//   - PRE_RESTORE snapshots created within the last 7 days are always protected.
//   - The newest 1 backup is kept per distinct calendar day (DailyKeep), ISO week (WeeklyKeep),
//     and calendar month (MonthlyKeep).
//   - Returned records are ordered oldest-first so sequential deletion removes oldest redundancies first.
func PlanRetentionPruning(records []BackupRecord, s BackupSettings, now time.Time) (toDelete []BackupRecord) {
	eligible := make([]BackupRecord, 0, len(records))
	for _, rec := range records {
		if !rec.LocalPresent || rec.DeletedAt != nil {
			continue
		}
		if rec.Status != StatusVerified && rec.Status != StatusRestored {
			continue
		}
		eligible = append(eligible, rec)
	}

	minKeep := s.MinKeep
	if minKeep < 1 {
		minKeep = 1
	}
	if len(eligible) <= minKeep {
		return nil
	}

	// Sort newest-first (deterministic tie-break on ID descending).
	sort.Slice(eligible, func(i, j int) bool {
		if !eligible[i].CreatedAt.Equal(eligible[j].CreatedAt) {
			return eligible[i].CreatedAt.After(eligible[j].CreatedAt)
		}
		return eligible[i].ID.String() > eligible[j].ID.String()
	})

	loc := asiaColomboLocation()
	preRestoreCutoff := now.Add(-preRestoreProtectionDuration)

	keep := make(map[uuid.UUID]bool, len(eligible))

	// 1. Hard safety floor: always protect the newest minKeep eligible backups.
	for i := 0; i < minKeep && i < len(eligible); i++ {
		keep[eligible[i].ID] = true
	}

	dailyKept := make(map[string]bool)
	weeklyKept := make(map[string]bool)
	monthlyKept := make(map[string]bool)

	for _, rec := range eligible {
		localTime := rec.CreatedAt.In(loc)

		// 2. Protect recent PRE_RESTORE snapshots for 7 days.
		if rec.TriggerType == TriggerPreRestore && !rec.CreatedAt.Before(preRestoreCutoff) {
			keep[rec.ID] = true
		}

		// 3. Daily buckets (most recent s.DailyKeep distinct Asia/Colombo calendar days).
		if s.DailyKeep > 0 {
			dayKey := localTime.Format("2006-01-02")
			if !dailyKept[dayKey] && len(dailyKept) < s.DailyKeep {
				dailyKept[dayKey] = true
				keep[rec.ID] = true
			}
		}

		// 4. Weekly buckets (most recent s.WeeklyKeep distinct Asia/Colombo ISO weeks).
		if s.WeeklyKeep > 0 {
			isoYear, isoWeek := localTime.ISOWeek()
			weekKey := fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
			if !weeklyKept[weekKey] && len(weeklyKept) < s.WeeklyKeep {
				weeklyKept[weekKey] = true
				keep[rec.ID] = true
			}
		}

		// 5. Monthly buckets (most recent s.MonthlyKeep distinct Asia/Colombo calendar months).
		if s.MonthlyKeep > 0 {
			monthKey := localTime.Format("2006-01")
			if !monthlyKept[monthKey] && len(monthlyKept) < s.MonthlyKeep {
				monthlyKept[monthKey] = true
				keep[rec.ID] = true
			}
		}
	}

	// Collect unkept records oldest-first.
	for i := len(eligible) - 1; i >= 0; i-- {
		rec := eligible[i]
		if !keep[rec.ID] {
			toDelete = append(toDelete, rec)
		}
	}
	return toDelete
}
