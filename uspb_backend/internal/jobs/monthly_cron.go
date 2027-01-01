package jobs

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/BalangodaUC/uspb_backend/internal/modules/envcert"
	"github.com/BalangodaUC/uspb_backend/pkg/database"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/robfig/cron/v3"
)

type JobRunner struct {
	cron *cron.Cron
	db   *sqlx.DB
}

// NewJobRunner creates a new cron runner instance configured for Asia/Colombo time.
func NewJobRunner(db *sqlx.DB) *JobRunner {
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		loc = time.FixedZone("Asia/Colombo", 5*3600+30*60)
	}
	c := cron.New(cron.WithLocation(loc))
	return &JobRunner{
		cron: c,
		db:   db,
	}
}

// StartCronJobs registers and starts scheduled municipal recurring jobs.
func (jr *JobRunner) StartCronJobs() {
	// Monthly job scheduled on the 1st of every month at 00:00 Asia/Colombo
	_, err := jr.cron.AddFunc("0 0 1 * *", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := jr.RunMonthlyGarbageFeeRoll(ctx); err != nil {
			log.Printf("[CRON ERROR] Monthly garbage fee assessment roll failed: %v", err)
		}
	})
	if err != nil {
		log.Printf("[CRON ERROR] Failed to register monthly assessment job: %v", err)
		return
	}

	// Daily job at 01:00 Asia/Colombo to flag expired environmental certificates promptly
	_, err = jr.cron.AddFunc("0 1 * * *", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := jr.RunEnvCertExpiryCheck(ctx); err != nil {
			log.Printf("[CRON ERROR] Daily environmental certificate expiry check failed: %v", err)
		}
	})
	if err != nil {
		log.Printf("[CRON ERROR] Failed to register daily environmental certificate expiry job: %v", err)
		return
	}

	jr.cron.Start()
	log.Println("[CRON] Municipal background cron scheduler started successfully (Asia/Colombo)")
}

// RunMonthlyGarbageFeeRoll ensures every active business has an annual fee assessment
// for the current Sri Lanka fiscal year and logs unpaid/overdue totals.
func (jr *JobRunner) RunMonthlyGarbageFeeRoll(ctx context.Context) error {
	if jr.db == nil {
		return nil
	}
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		loc = time.FixedZone("Asia/Colombo", 5*3600+30*60)
	}
	year := time.Now().In(loc).Year()

	var createdCount int
	var unpaidCount int
	err = database.WithRLS(ctx, jr.db, database.RLSContext{Role: "ADMIN"}, func(tx *sqlx.Tx) error {
		var missing []struct {
			ID                 string  `db:"id"`
			BusinessName       string  `db:"business_name"`
			RegistrationNumber string  `db:"registration_number"`
			BusinessType       string  `db:"business_type"`
			Price              float64 `db:"price"`
		}
		if err := tx.SelectContext(ctx, &missing, `
			SELECT b.id, b.business_name, b.registration_number, b.business_type, b.price
			FROM businesses b
			WHERE b.status = 'active'
			  AND EXTRACT(YEAR FROM b.created_at AT TIME ZONE 'Asia/Colombo')::INT <= $1
			  AND NOT EXISTS (
				  SELECT 1 FROM garbage_fee_payments p
				  WHERE p.business_id = b.id AND p.fee_year = $1 AND p.is_reversed = FALSE
			  )
		`, year); err != nil {
			return err
		}

		now := time.Now().UTC()
		note := fmt.Sprintf("Auto-generated monthly assessment roll for FY %d.", year)
		for _, b := range missing {
			res, err := tx.ExecContext(ctx, `
				INSERT INTO garbage_fee_payments (
					id, business_id, business_name, registration_number, business_type,
					fee_year, amount, status, notes, is_reversed, created_at, updated_at
				) VALUES ($1, $2, $3, $4, $5, $6, $7, 'unpaid', $8, FALSE, $9, $9)
				ON CONFLICT DO NOTHING
			`, "pay-"+uuid.NewString(), b.ID, b.BusinessName, b.RegistrationNumber, b.BusinessType, year, b.Price, note, now)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				createdCount++
			}
		}

		return tx.GetContext(ctx, &unpaidCount, `
			SELECT COUNT(*) FROM garbage_fee_payments
			WHERE fee_year = $1 AND status = 'unpaid' AND is_reversed = FALSE
		`, year)
	})
	if err != nil {
		return err
	}

	log.Printf("[CRON] FY %d Garbage Fee roll complete: %d new assessment(s) created, %d unpaid account(s) pending.", year, createdCount, unpaidCount)
	return nil
}

// RunEnvCertExpiryCheck flags approved environmental certificates whose expiry date
// has passed in Asia/Colombo time. Executes under ADMIN + AuthFlow RLS context.
func (jr *JobRunner) RunEnvCertExpiryCheck(ctx context.Context) error {
	if jr.db == nil {
		return nil
	}
	repo := envcert.NewRepository(jr.db)
	res, err := repo.FlagExpired(ctx, envcert.ActorContext{
		Role:     envcert.RoleAdmin,
		AuthFlow: true,
		IP:       "127.0.0.1",
	})
	if err != nil {
		return err
	}
	log.Printf("[CRON] Environmental certificate expiry scan (%s): %d certificate(s) marked EXPIRED.", res.CheckedDate, res.ExpiredCount)
	return nil
}

// Stop terminates active cron schedulers.
func (jr *JobRunner) Stop() {
	if jr.cron != nil {
		jr.cron.Stop()
	}
}
