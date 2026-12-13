package backups

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func makeTestRecord(createdAt time.Time, trigger, status string, localPresent bool) BackupRecord {
	return BackupRecord{
		ID:            uuid.New(),
		Filename:      "uspb-backup-" + createdAt.In(asiaColomboLocation()).Format("20060102-150405") + "-" + uuid.New().String()[:8] + ".uspb.enc",
		TriggerType:   trigger,
		Status:        status,
		Encrypted:     true,
		LocalPresent:  localPresent,
		OffsiteStatus: OffsiteDisabled,
		CreatedAt:     createdAt,
	}
}

func TestPlanRetentionPruning_RespectsSafetyFloor(t *testing.T) {
	loc := asiaColomboLocation()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, loc)
	settings := BackupSettings{
		DailyKeep:   1,
		WeeklyKeep:  0,
		MonthlyKeep: 0,
		MinKeep:     5,
	}

	// 6 verified local backups when min_keep=5 must delete at most 1 (the oldest).
	six := make([]BackupRecord, 0, 6)
	for i := 0; i < 6; i++ {
		six = append(six, makeTestRecord(now.Add(-time.Duration(i)*24*time.Hour), TriggerScheduled, StatusVerified, true))
	}
	toDelete := PlanRetentionPruning(six, settings, now)
	if len(toDelete) != 1 {
		t.Fatalf("expected exactly 1 backup to delete with 6 backups and min_keep=5, got %d", len(toDelete))
	}
	if toDelete[0].ID != six[5].ID {
		t.Fatalf("expected oldest backup %s to be deleted, got %s", six[5].ID, toDelete[0].ID)
	}

	// 4 verified local backups when min_keep=5 must delete 0.
	four := six[:4]
	if got := PlanRetentionPruning(four, settings, now); len(got) != 0 {
		t.Fatalf("expected 0 deletions when count (4) < min_keep (5), got %d", len(got))
	}

	// Non-local, deleted, or RUNNING records must never be scheduled for deletion.
	deletedAt := now.Add(-time.Hour)
	mixed := append([]BackupRecord(nil), six...)
	mixed = append(mixed,
		makeTestRecord(now.Add(-90*24*time.Hour), TriggerScheduled, StatusVerified, false),
		makeTestRecord(now.Add(-100*24*time.Hour), TriggerScheduled, StatusRunning, true),
		makeTestRecord(now.Add(-110*24*time.Hour), TriggerScheduled, StatusFailed, true),
	)
	alreadyDeleted := makeTestRecord(now.Add(-120*24*time.Hour), TriggerScheduled, StatusVerified, true)
	alreadyDeleted.DeletedAt = &deletedAt
	mixed = append(mixed, alreadyDeleted)

	toDeleteMixed := PlanRetentionPruning(mixed, settings, now)
	if len(toDeleteMixed) != 1 || toDeleteMixed[0].ID != six[5].ID {
		t.Fatalf("expected only oldest verified local backup to be deleted, got %d: %+v", len(toDeleteMixed), toDeleteMixed)
	}
}

func TestPlanRetentionPruning_GFSDailyWeeklyMonthly(t *testing.T) {
	loc := asiaColomboLocation()
	// Sunday 2026-12-27 18:00 Asia/Colombo (ISO week 2026-W52).
	now := time.Date(2026, 12, 27, 18, 0, 0, 0, loc)
	settings := BackupSettings{
		DailyKeep:   3,
		WeeklyKeep:  2,
		MonthlyKeep: 2,
		MinKeep:     1,
	}

	// Two backups on the same Asia/Colombo calendar day (even though UTC crosses midnight!).
	// 2026-12-27 02:00 IST == 2026-12-26 20:30 UTC
	// 2026-12-27 10:00 IST == 2026-12-27 04:30 UTC
	day1New := makeTestRecord(time.Date(2026, 12, 27, 10, 0, 0, 0, loc).UTC(), TriggerScheduled, StatusVerified, true)
	day1Old := makeTestRecord(time.Date(2026, 12, 27, 2, 0, 0, 0, loc).UTC(), TriggerScheduled, StatusVerified, true)
	// Recent PRE_RESTORE (< 7 days) on same day must be protected.
	preRestoreRecent := makeTestRecord(now.Add(-3*24*time.Hour), TriggerPreRestore, StatusVerified, true)
	// Old PRE_RESTORE (> 7 days) is eligible for pruning if outside GFS buckets.
	preRestoreOld := makeTestRecord(time.Date(2026, 12, 10, 12, 0, 0, 0, loc), TriggerPreRestore, StatusVerified, true)
	// Daily slot 2: 2026-12-26
	day2 := makeTestRecord(time.Date(2026, 12, 26, 2, 0, 0, 0, loc), TriggerScheduled, StatusVerified, true)
	// Daily slot 3: 2026-12-25
	day3 := makeTestRecord(time.Date(2026, 12, 25, 2, 0, 0, 0, loc), TriggerScheduled, StatusVerified, true)
	// Weekly slot 2 (ISO week 2026-W51: 2026-12-19 Saturday) — newest in W51 kept.
	week2Keep := makeTestRecord(time.Date(2026, 12, 19, 2, 0, 0, 0, loc), TriggerScheduled, StatusVerified, true)
	// Earlier in W51 (2026-12-15 Tuesday) — not newest in W51, outside daily 3 -> delete.
	week2Drop := makeTestRecord(time.Date(2026, 12, 15, 2, 0, 0, 0, loc), TriggerScheduled, StatusVerified, true)
	// Monthly slot 2 (2026-11) — kept.
	month2Keep := makeTestRecord(time.Date(2026, 11, 20, 2, 0, 0, 0, loc), TriggerScheduled, StatusVerified, true)
	// Older month (2026-10) — outside monthly_keep=2 -> delete.
	month3Drop := makeTestRecord(time.Date(2026, 10, 20, 2, 0, 0, 0, loc), TriggerScheduled, StatusVerified, true)

	all := []BackupRecord{
		day1New, day1Old, preRestoreRecent, preRestoreOld,
		day2, day3, week2Keep, week2Drop, month2Keep, month3Drop,
	}

	toDelete := PlanRetentionPruning(all, settings, now)
	deletedIDs := make(map[uuid.UUID]bool, len(toDelete))
	for _, r := range toDelete {
		deletedIDs[r.ID] = true
	}

	wantKeep := map[string]BackupRecord{
		"day1New":          day1New,
		"day2":             day2,
		"day3":             day3,
		"preRestoreRecent": preRestoreRecent,
		"week2Keep":        week2Keep,
		"month2Keep":       month2Keep,
	}
	for name, rec := range wantKeep {
		if deletedIDs[rec.ID] {
			t.Errorf("expected %s (%s) to be kept, but it was marked for deletion", name, rec.CreatedAt)
		}
	}

	wantDelete := map[string]BackupRecord{
		"day1Old":       day1Old,
		"preRestoreOld": preRestoreOld,
		"week2Drop":     week2Drop,
		"month3Drop":    month3Drop,
	}
	for name, rec := range wantDelete {
		if !deletedIDs[rec.ID] {
			t.Errorf("expected %s (%s) to be deleted, but it was kept", name, rec.CreatedAt)
		}
	}
}
