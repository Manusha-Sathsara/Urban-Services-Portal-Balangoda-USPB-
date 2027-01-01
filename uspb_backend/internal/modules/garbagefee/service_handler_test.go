package garbagefee

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func floatPtrTest(v float64) *float64 { return &v }
func intPtrTest(v int) *int           { return &v }
func strPtrTest(v string) *string     { return &v }

func TestRegisterAndTariffEnforcement(t *testing.T) {
	ctx := context.Background()
	svc := NewService(newMemoryRepository())
	officer := ActorContext{UserID: 10, Role: RoleFeeOfficer, IP: "127.0.0.1"}
	admin := ActorContext{UserID: 1, Role: RoleAdmin, IP: "127.0.0.1"}

	// Fixed-rate Supermarket (category 7 = 15,600) rejects tampered price from FEE_OFFICER.
	_, err := svc.RegisterBusiness(ctx, officer, CreateBusinessRequest{
		BusinessName:  "Tampered Market",
		OwnerName:     "A. Perera",
		Address:       "Main St",
		ContactNumber: "0712345678",
		CategoryID:    intPtrTest(7),
		Price:         floatPtrTest(1.00),
		FeeYear:       intPtrTest(colomboYear()),
	})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for tampered fixed tariff, got %v", err)
	}

	// ADMIN without override reason is also rejected.
	_, err = svc.RegisterBusiness(ctx, admin, CreateBusinessRequest{
		BusinessName:  "Admin No Reason",
		OwnerName:     "A. Perera",
		Address:       "Main St",
		ContactNumber: "0712345678",
		CategoryID:    intPtrTest(7),
		Price:         floatPtrTest(10000),
		FeeYear:       intPtrTest(colomboYear()),
	})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for admin override without reason, got %v", err)
	}

	// Valid Supermarket registered by FEE_OFFICER auto-assigns official 15,600 tariff + sequential reg no.
	biz, err := svc.RegisterBusiness(ctx, officer, CreateBusinessRequest{
		BusinessName:  "Balangoda Fresh Mart",
		OwnerName:     "S. Silva",
		OwnerIDNumber: "199012345678",
		Address:       "No. 10, Main St",
		ContactNumber: "077-123-4567",
		CategoryID:    intPtrTest(7),
		FeeYear:       intPtrTest(colomboYear()),
	})
	if err != nil {
		t.Fatalf("register valid supermarket: %v", err)
	}
	if biz.Price != 15600 {
		t.Fatalf("expected official tariff 15600, got %.2f", biz.Price)
	}
	if biz.RegistrationNumber == "" {
		t.Fatalf("expected auto-generated registration number")
	}

	// ADMIN override WITH written reason succeeds.
	waived, err := svc.RegisterBusiness(ctx, admin, CreateBusinessRequest{
		BusinessName:      "Charity Shop",
		OwnerName:         "M. Fernando",
		Address:           "Temple Rd",
		ContactNumber:     "0452287100",
		CategoryID:        intPtrTest(7),
		Price:             floatPtrTest(5000),
		FeeOverrideReason: strPtrTest("Approved council waiver #2027-04"),
		FeeYear:           intPtrTest(colomboYear()),
	})
	if err != nil {
		t.Fatalf("expected admin waiver with reason to succeed, got %v", err)
	}
	if waived.Price != 5000 {
		t.Fatalf("expected overridden price 5000, got %.2f", waived.Price)
	}

	// Invalid category, NIC, phone, and NaN/3-decimal money rejected.
	if _, err := svc.RegisterBusiness(ctx, officer, CreateBusinessRequest{
		BusinessName: "Bad Cat", OwnerName: "X", Address: "Y", ContactNumber: "0712345678", CategoryID: intPtrTest(999),
	}); !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation for unknown category, got %v", err)
	}
	if _, err := svc.RegisterBusiness(ctx, officer, CreateBusinessRequest{
		BusinessName: "Bad NIC", OwnerName: "X", OwnerIDNumber: "abcdefghi", Address: "Y", ContactNumber: "0712345678", CategoryID: intPtrTest(14),
	}); !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation for invalid NIC, got %v", err)
	}
	if _, err := validateMoney(math.NaN(), false); !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation for NaN")
	}
	if _, err := validateMoney(100.123, false); !errors.Is(err, ErrValidation) {
		t.Errorf("expected ErrValidation for >2 decimals")
	}
}

func TestPaymentConflictIdempotencyAndReversal(t *testing.T) {
	ctx := context.Background()
	svc := NewService(newMemoryRepository())
	officer := ActorContext{UserID: 10, Role: RoleFeeOfficer, IP: "127.0.0.1"}
	admin := ActorContext{UserID: 1, Role: RoleAdmin, IP: "127.0.0.1"}
	yr := colomboYear()

	// Create inactive business (no auto unpaid assessment) so we can record fresh payment.
	biz, err := svc.RegisterBusiness(ctx, officer, CreateBusinessRequest{
		BusinessName:  "Bakery Test",
		OwnerName:     "K. Perera",
		Address:       "New Town",
		ContactNumber: "0711112222",
		CategoryID:    intPtrTest(3), // 6,500
		Status:        "inactive",
		FeeYear:       intPtrTest(yr),
	})
	if err != nil {
		t.Fatalf("create business: %v", err)
	}

	// Non-admin receipt spoofing rejected.
	if _, err := svc.RecordPayment(ctx, officer, CreatePaymentRequest{
		BusinessID:    biz.ID,
		FeeYear:       yr,
		Amount:        floatPtrTest(6500),
		Status:        "paid",
		ReceiptNumber: strPtrTest("FAKE-999"),
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for non-admin receipt number, got %v", err)
	}

	// Record valid payment with Idempotency-Key.
	p1, err := svc.RecordPayment(ctx, officer, CreatePaymentRequest{
		BusinessID:     biz.ID,
		FeeYear:        yr,
		Amount:         floatPtrTest(6500),
		Status:         "paid",
		PaymentDate:    strPtrTest("2027-01-01"),
		IdempotencyKey: "idem-key-1",
	})
	if err != nil {
		t.Fatalf("record valid payment: %v", err)
	}
	if p1.ReceiptNumber == nil || *p1.ReceiptNumber == "" {
		t.Fatalf("expected server-assigned receipt number")
	}

	// Replay with same Idempotency-Key returns same record without conflict.
	pReplay, err := svc.RecordPayment(ctx, officer, CreatePaymentRequest{
		BusinessID:     biz.ID,
		FeeYear:        yr,
		Amount:         floatPtrTest(6500),
		Status:         "paid",
		IdempotencyKey: "idem-key-1",
	})
	if err != nil {
		t.Fatalf("idempotent replay failed: %v", err)
	}
	if pReplay.ID != p1.ID {
		t.Fatalf("expected same payment ID on idempotent replay, got %s vs %s", pReplay.ID, p1.ID)
	}

	// Second payment for same business/year with new key returns ErrConflict.
	if _, err := svc.RecordPayment(ctx, officer, CreatePaymentRequest{
		BusinessID:     biz.ID,
		FeeYear:        yr,
		Amount:         floatPtrTest(6500),
		Status:         "paid",
		IdempotencyKey: "idem-key-2",
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate year payment, got %v", err)
	}

	// Silent revert paid -> unpaid is rejected.
	if _, err := svc.UpdatePayment(ctx, officer, p1.ID, UpdatePaymentRequest{
		Status: strPtrTest("unpaid"),
	}); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict when reverting paid->unpaid, got %v", err)
	}

	// FEE_OFFICER cannot reverse.
	if _, err := svc.ReversePayment(ctx, officer, p1.ID, "Mistaken entry"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for officer reversal, got %v", err)
	}

	// ADMIN reverses with reason -> status reversed, original receipt preserved.
	rev, err := svc.ReversePayment(ctx, admin, p1.ID, "Wrong business selected at counter")
	if err != nil {
		t.Fatalf("admin reverse failed: %v", err)
	}
	if !rev.IsReversed || rev.Status != "reversed" || rev.ReceiptNumber == nil || *rev.ReceiptNumber != *p1.ReceiptNumber {
		t.Fatalf("expected reversed record preserving receipt number, got %+v", rev)
	}

	// Corrected payment can now be recorded for the same business and year.
	p2, err := svc.RecordPayment(ctx, officer, CreatePaymentRequest{
		BusinessID:     biz.ID,
		FeeYear:        yr,
		Amount:         floatPtrTest(6500),
		Status:         "paid",
		IdempotencyKey: "idem-key-3",
	})
	if err != nil {
		t.Fatalf("re-recording corrected payment after reversal failed: %v", err)
	}
	if p2.ID == p1.ID {
		t.Fatalf("expected distinct payment record after reversal")
	}
}

func TestHandlerRoutes_DeleteDisabledAndAdminReverse(t *testing.T) {
	mem := newMemoryRepository()
	svc := NewService(mem)
	h := NewHandler(svc)

	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("user_id", 10)
		c.Locals("role", c.Get("X-Test-Role", RoleFeeOfficer))
		return c.Next()
	})
	adminOnly := func(c *fiber.Ctx) error {
		if c.Locals("role") != RoleAdmin {
			return c.SendStatus(fiber.StatusForbidden)
		}
		return c.Next()
	}
	h.RegisterRoutes(app.Group("/api/v1"), adminOnly)

	// Hard deletes return 405 Method Not Allowed.
	resp, _ := app.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/garbage-fees/businesses/biz-1", nil))
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("DELETE business: got %d, want 405", resp.StatusCode)
	}
	resp, _ = app.Test(httptest.NewRequest(http.MethodDelete, "/api/v1/garbage-fees/payments/pay-1", nil))
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("DELETE payment: got %d, want 405", resp.StatusCode)
	}

	// Non-admin cannot call reverse endpoint.
	body, _ := json.Marshal(ReversePaymentRequest{Reason: "Wrong receipt"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/garbage-fees/payments/pay-1/reverse", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-Role", RoleFeeOfficer)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("FEE_OFFICER reverse: got %d, want 403", resp.StatusCode)
	}
}

func TestSequentialNumberingPast999And9999(t *testing.T) {
	mem := newMemoryRepository()
	mem.sequences["REG-2027"] = 999
	mem.sequences["REC-2027"] = 9999
	svc := NewService(mem)
	ctx := context.Background()
	actor := ActorContext{UserID: 1, Role: RoleAdmin}

	reg, err := svc.GetNextRegistrationNumber(ctx, actor, 2027)
	if err != nil || reg != "BAL-BUS-2027-1000" {
		t.Fatalf("expected BAL-BUS-2027-1000, got %q (err=%v)", reg, err)
	}
	rec, err := svc.GetNextReceiptNumber(ctx, actor, 2027)
	if err != nil || rec != "REC-2027-10000" {
		t.Fatalf("expected REC-2027-10000, got %q (err=%v)", rec, err)
	}
}
