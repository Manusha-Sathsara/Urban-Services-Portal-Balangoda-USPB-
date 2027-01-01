package envcert

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/BalangodaUC/uspb_backend/pkg/database"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

func TestPostgresRLS_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL FORCE RLS integration test")
	}

	db, err := sqlx.Connect("pgx", dsn)
	if err != nil {
		t.Fatalf("connect test db: %v", err)
	}
	defer db.Close()

	repo, err := NewRepositoryWithEnv(db, "test")
	if err != nil {
		t.Fatalf("schema check failed: %v", err)
	}
	svc := NewService(repo)
	ctx := context.Background()

	envActor := ActorContext{Role: RoleEnvOfficer, AuthFlow: true, IP: "127.0.0.1"}
	adminActor := ActorContext{Role: RoleAdmin, AuthFlow: true, IP: "127.0.0.1"}

	// Create record with Sinhala ZWJ + Idempotency-Key
	siName := "ශ්‍රී ලංකා මුද්‍රණාලය"
	siOwner := "නිමල් පෙරේරා"
	siAddr := "අංක 10, ප්‍රධාන වීදිය, බළන්ගොඩ"
	idemKey := fmt.Sprintf("rls-test-create-%d", time.Now().UnixNano())
	validYrs := 1

	created, replayed, err := svc.CreateCert(ctx, envActor, CreateCertInput{
		BusinessName:     "Sri Lanka Press RLS Test",
		BusinessNameSi:   &siName,
		OwnerName:        "Nimal Perera",
		OwnerNameSi:      &siOwner,
		OwnerNIC:         "198512345678",
		ContactPhone:     "0771234567",
		Address:          "No. 10, Main Street, Balangoda",
		AddressSi:        &siAddr,
		BusinessCategory: "Printing Services",
		ValidityYears:    &validYrs,
		IdempotencyKey:   idemKey,
	})
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if replayed {
		t.Fatal("expected replayed=false on first create")
	}
	t.Cleanup(func() {
		// Cleanup not possible via uspb_app (no DELETE grant); test runs inside ephemeral CI DB.
		_ = created
	})
	if created.Status != StatusPending {
		t.Fatalf("expected PENDING, got %s", created.Status)
	}
	if created.BusinessNameSi == nil || *created.BusinessNameSi != siName {
		t.Fatalf("Sinhala ZWJ corrupted on round-trip: got %v, want %q", created.BusinessNameSi, siName)
	}

	// Idempotent retry returns the same record ID with replayed=true
	retry, replayed, err := svc.CreateCert(ctx, envActor, CreateCertInput{
		BusinessName:     "Sri Lanka Press RLS Test",
		OwnerName:        "Nimal Perera",
		OwnerNIC:         "198512345678",
		ContactPhone:     "0771234567",
		Address:          "No. 10, Main Street, Balangoda",
		BusinessCategory: "Printing Services",
		IdempotencyKey:   idemKey,
	})
	if err != nil {
		t.Fatalf("idempotent retry failed: %v", err)
	}
	if !replayed || retry.ID != created.ID {
		t.Fatalf("idempotency created duplicate or missed replay: replayed=%v got=%d want=%d", replayed, retry.ID, created.ID)
	}

	// Reusing same Idempotency-Key with different payload must return ErrConflict
	if _, _, err := svc.CreateCert(ctx, envActor, CreateCertInput{
		BusinessName:     "Different Business Name",
		OwnerName:        "Other Person",
		OwnerNIC:         "199012345678",
		ContactPhone:     "0771234567",
		Address:          "No. 10, Main Street, Balangoda",
		BusinessCategory: "Printing Services",
		IdempotencyKey:   idemKey,
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on mismatched idempotency replay, got %v", err)
	}

	// Cross-role isolation under FORCE RLS: FEE_OFFICER sees 0 rows across all 3 tables
	var feeCount, renewCount, seqCount int
	if err := database.WithRLS(ctx, db, database.RLSContext{Role: "FEE_OFFICER", AuthFlow: true}, func(tx *sqlx.Tx) error {
		if err := tx.GetContext(ctx, &feeCount, `SELECT COUNT(*) FROM env_cert_businesses WHERE id = $1`, created.ID); err != nil {
			return err
		}
		if err := tx.GetContext(ctx, &renewCount, `SELECT COUNT(*) FROM env_cert_renewals WHERE cert_id = $1`, created.ID); err != nil {
			return err
		}
		return tx.GetContext(ctx, &seqCount, `SELECT COUNT(*) FROM env_cert_sequences`)
	}); err != nil {
		t.Fatalf("FEE_OFFICER query failed: %v", err)
	}
	if feeCount != 0 || renewCount != 0 || seqCount != 0 {
		t.Fatalf("RLS leak: FEE_OFFICER saw biz=%d renewals=%d seq=%d (want all 0)", feeCount, renewCount, seqCount)
	}

	// Direct DELETE privilege must be denied to uspb_app
	err = database.WithRLS(ctx, db, database.RLSContext{Role: RoleAdmin, AuthFlow: true}, func(tx *sqlx.Tx) error {
		_, delErr := tx.ExecContext(ctx, `DELETE FROM env_cert_businesses WHERE id = $1`, created.ID)
		return delErr
	})
	if err == nil {
		t.Fatal("expected DELETE privilege to be denied for uspb_app")
	}

	// Pending -> Approved directly must be blocked
	if _, err := svc.UpdateCertStatus(ctx, envActor, created.ID, UpdateStatusInput{Status: StatusApproved}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for PENDING -> APPROVED, got %v", err)
	}

	// Valid workflow: PENDING -> UNDER_INSPECTION -> APPROVED
	note := "Site inspected and compliant"
	if _, err := svc.UpdateCertStatus(ctx, envActor, created.ID, UpdateStatusInput{
		Status:          StatusUnderInspection,
		InspectionNotes: &note,
	}); err != nil {
		t.Fatalf("PENDING -> UNDER_INSPECTION failed: %v", err)
	}

	approved, err := svc.UpdateCertStatus(ctx, envActor, created.ID, UpdateStatusInput{
		Status:        StatusApproved,
		ValidityYears: &validYrs,
	})
	if err != nil {
		t.Fatalf("UNDER_INSPECTION -> APPROVED failed: %v", err)
	}
	if approved.IssuedDate == nil || approved.ExpiryDate == nil {
		t.Fatalf("approved cert missing issued/expiry dates: %+v", approved)
	}

	// Reject premature renewal (fresh 1-year certificate has > 90 days remaining)
	if _, _, err := svc.RenewCert(ctx, envActor, created.ID, RenewCertInput{ValidityYears: &validYrs}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on premature renewal, got %v", err)
	}

	// ENV_OFFICER cannot rewrite core legal identity on an APPROVED certificate
	newName := "Tampered Legal Name"
	if _, err := svc.UpdateCertDetails(ctx, envActor, created.ID, UpdateCertInput{BusinessName: &newName}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when ENV_OFFICER edits legal business_name on APPROVED cert, got %v", err)
	}

	// ENV_OFFICER CAN still fix Sinhala print typo on an APPROVED certificate
	typoFix := "ශ්‍රී ලංකා මුද්‍රණාලය (පුද්.)"
	if _, err := svc.UpdateCertDetails(ctx, envActor, created.ID, UpdateCertInput{BusinessNameSi: &typoFix}); err != nil {
		t.Fatalf("expected ENV_OFFICER Sinhala typo fix to succeed, got %v", err)
	}

	// Force past expiry date via admin UPDATE to test expiry scan + renewal history append-only
	if err := database.WithRLS(ctx, db, database.RLSContext{Role: RoleAdmin, AuthFlow: true}, func(tx *sqlx.Tx) error {
		_, uErr := tx.ExecContext(ctx, `
			UPDATE env_cert_businesses
			SET issued_date = (NOW() AT TIME ZONE 'Asia/Colombo')::DATE - INTERVAL '400 days',
			    expiry_date = (NOW() AT TIME ZONE 'Asia/Colombo')::DATE - INTERVAL '35 days'
			WHERE id = $1
		`, created.ID)
		return uErr
	}); err != nil {
		t.Fatalf("backdate test cert failed: %v", err)
	}

	// Overdue APPROVED cert reports IsExpired=true even before cron runs
	overdue, err := svc.GetCert(ctx, envActor, created.ID)
	if err != nil {
		t.Fatalf("GetCert overdue failed: %v", err)
	}
	if !overdue.IsExpired {
		t.Fatalf("expected IsExpired=true on overdue APPROVED cert before expiry scan")
	}

	scanRes, err := svc.CheckAndExpireCerts(ctx, adminActor)
	if err != nil {
		t.Fatalf("CheckAndExpireCerts failed: %v", err)
	}
	if scanRes.ExpiredCount < 1 {
		t.Fatalf("expected at least 1 expired certificate, got %d", scanRes.ExpiredCount)
	}

	// Renew expired certificate with idempotency key
	renewKey := fmt.Sprintf("rls-test-renew-%d", time.Now().UnixNano())
	renewNote := "Annual inspection passed for renewal"
	renewed, renewReplayed, err := svc.RenewCert(ctx, envActor, created.ID, RenewCertInput{
		ValidityYears:  &validYrs,
		Notes:          &renewNote,
		IdempotencyKey: renewKey,
	})
	if err != nil {
		t.Fatalf("renewal failed: %v", err)
	}
	if renewReplayed || renewed.Status != StatusApproved || renewed.RenewalCount != 1 {
		t.Fatalf("unexpected renewed state: replayed=%v status=%s renewal_count=%d", renewReplayed, renewed.Status, renewed.RenewalCount)
	}

	// Idempotent renewal retry must NOT increment renewal_count
	renewRetry, renewReplayed2, err := svc.RenewCert(ctx, envActor, created.ID, RenewCertInput{
		ValidityYears:  &validYrs,
		Notes:          &renewNote,
		IdempotencyKey: renewKey,
	})
	if err != nil {
		t.Fatalf("idempotent renewal retry failed: %v", err)
	}
	if !renewReplayed2 || renewRetry.RenewalCount != 1 {
		t.Fatalf("duplicate renewal incremented count or missed replay: replayed=%v count=%d", renewReplayed2, renewRetry.RenewalCount)
	}

	history, err := svc.ListRenewals(ctx, envActor, created.ID, 1, 20)
	if err != nil {
		t.Fatalf("ListRenewals failed: %v", err)
	}
	if history.Total != 1 {
		t.Fatalf("expected 1 renewal history row, got %d", history.Total)
	}

	// Append-only: UPDATE and DELETE privileges on env_cert_renewals must be denied
	err = database.WithRLS(ctx, db, database.RLSContext{Role: RoleAdmin, AuthFlow: true}, func(tx *sqlx.Tx) error {
		_, uErr := tx.ExecContext(ctx, `UPDATE env_cert_renewals SET notes = 'tampered' WHERE cert_id = $1`, created.ID)
		return uErr
	})
	if err == nil {
		t.Fatal("expected UPDATE privilege on append-only env_cert_renewals to be denied for uspb_app")
	}
	err = database.WithRLS(ctx, db, database.RLSContext{Role: RoleAdmin, AuthFlow: true}, func(tx *sqlx.Tx) error {
		_, dErr := tx.ExecContext(ctx, `DELETE FROM env_cert_renewals WHERE cert_id = $1`, created.ID)
		return dErr
	})
	if err == nil {
		t.Fatal("expected DELETE privilege on append-only env_cert_renewals to be denied for uspb_app")
	}
}
