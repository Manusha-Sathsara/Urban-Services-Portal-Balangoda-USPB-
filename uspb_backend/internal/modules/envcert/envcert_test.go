package envcert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
)

type mockRepo struct {
	certs       map[int]*EnvironmentalCert
	renewals    map[int][]EnvCertRenewal
	nextID      int
	lastCreate  CreateCertInput
	lastStatus  UpdateStatusInput
	lastRenew   RenewCertInput
	lastDays    int
	returnErr   error
	expireCount int
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		certs:    map[int]*EnvironmentalCert{},
		renewals: map[int][]EnvCertRenewal{},
		nextID:   1,
	}
}

func (m *mockRepo) List(_ context.Context, _ ActorContext, filter CertListFilter) (*CertListResult, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	items := make([]EnvironmentalCert, 0, len(m.certs))
	for _, c := range m.certs {
		if len(filter.Statuses) > 0 {
			matched := false
			for _, st := range filter.Statuses {
				if c.Status == st {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		items = append(items, *c)
	}
	return &CertListResult{Records: items, Total: len(items), Page: filter.Page, Limit: filter.Limit}, nil
}

func (m *mockRepo) GetStats(_ context.Context, _ ActorContext) (*CertStats, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	return &CertStats{TotalApplications: len(m.certs)}, nil
}

func (m *mockRepo) ListApproved(_ context.Context, _ ActorContext, page, limit int) (*CertListResult, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	items := []EnvironmentalCert{}
	for _, c := range m.certs {
		if c.Status == StatusApproved {
			items = append(items, *c)
		}
	}
	return &CertListResult{Records: items, Total: len(items), Page: page, Limit: limit}, nil
}

func (m *mockRepo) ListExpiringSoon(_ context.Context, _ ActorContext, days, page, limit int) (*CertListResult, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	m.lastDays = days
	items := []EnvironmentalCert{}
	for _, c := range m.certs {
		if c.Status == StatusExpired || c.IsRenewalDue {
			items = append(items, *c)
		}
	}
	return &CertListResult{Records: items, Total: len(items), Page: page, Limit: limit}, nil
}

func (m *mockRepo) GetByID(_ context.Context, _ ActorContext, id int) (*EnvironmentalCert, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	c, ok := m.certs[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *c
	return &cp, nil
}

func (m *mockRepo) ListRenewals(_ context.Context, _ ActorContext, certID, page, limit int) (*RenewalHistoryResult, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	if _, ok := m.certs[certID]; !ok {
		return nil, ErrNotFound
	}
	items := m.renewals[certID]
	return &RenewalHistoryResult{Records: items, Total: len(items), Page: page, Limit: limit}, nil
}

func (m *mockRepo) Create(_ context.Context, actor ActorContext, input CreateCertInput) (*EnvironmentalCert, bool, error) {
	if m.returnErr != nil {
		return nil, false, m.returnErr
	}
	m.lastCreate = input
	id := m.nextID
	m.nextID++
	uid := actor.UserID
	c := &EnvironmentalCert{
		ID:                 id,
		RegistrationNo:     "ENV-BAL-2027-0001",
		BusinessName:       input.BusinessName,
		BusinessNameSi:     input.BusinessNameSi,
		OwnerName:          input.OwnerName,
		OwnerNameSi:        input.OwnerNameSi,
		OwnerNIC:           input.OwnerNIC,
		ContactPhone:       input.ContactPhone,
		ContactEmail:       input.ContactEmail,
		Address:            input.Address,
		AddressSi:          input.AddressSi,
		WardNo:             input.WardNo,
		BusinessCategory:   input.BusinessCategory,
		BusinessCategorySi: input.BusinessCategorySi,
		Status:             StatusPending,
		ValidityYears:      *input.ValidityYears,
		CreatedBy:          &uid,
		CreatedAt:          time.Now().UTC(),
		UpdatedAt:          time.Now().UTC(),
	}
	m.certs[id] = c
	cp := *c
	return &cp, false, nil
}

func (m *mockRepo) UpdateDetails(_ context.Context, _ ActorContext, id int, input UpdateCertInput) (*EnvironmentalCert, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	c, ok := m.certs[id]
	if !ok {
		return nil, ErrNotFound
	}
	if input.BusinessNameSi != nil {
		c.BusinessNameSi = emptyToNil(*input.BusinessNameSi)
	}
	cp := *c
	return &cp, nil
}

func (m *mockRepo) UpdateStatus(_ context.Context, actor ActorContext, id int, input UpdateStatusInput) (*EnvironmentalCert, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	m.lastStatus = input
	c, ok := m.certs[id]
	if !ok {
		return nil, ErrNotFound
	}
	if ok, err := isValidManualTransition(c.Status, input.Status, actor.Role); !ok {
		return nil, err
	}
	c.Status = input.Status
	cp := *c
	return &cp, nil
}

func (m *mockRepo) Renew(_ context.Context, _ ActorContext, id int, input RenewCertInput) (*EnvironmentalCert, bool, error) {
	if m.returnErr != nil {
		return nil, false, m.returnErr
	}
	m.lastRenew = input
	c, ok := m.certs[id]
	if !ok {
		return nil, false, ErrNotFound
	}
	c.Status = StatusApproved
	c.RenewalCount++
	cp := *c
	return &cp, false, nil
}

func (m *mockRepo) FlagExpired(_ context.Context, _ ActorContext) (*ExpiryCheckResult, error) {
	if m.returnErr != nil {
		return nil, m.returnErr
	}
	return &ExpiryCheckResult{ExpiredCount: m.expireCount, CheckedDate: colomboToday().Format("2006-01-02")}, nil
}

func TestSanitizeSinhalaSafeText_PreservesZWJAndStripsBiDi(t *testing.T) {
	input := "  \u202eශ්‍රී\u200b ලංකා\u200c මිශ්‍ර මුද්‍රණාලය\ufeff  "
	got, err := sanitizeSinhalaSafeText(input, 255, false, "business name")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "ශ්‍රී ලංකා මිශ්‍ර මුද්‍රණාලය"
	if got != want {
		t.Fatalf("got %q (%x), want %q (%x)", got, got, want, want)
	}
	if !strings.ContainsRune(got, '\u200d') {
		t.Fatal("expected U+200D ZWJ to be preserved")
	}
}

func TestStateMachine_RejectsIllegalTransitions(t *testing.T) {
	cases := []struct {
		from, to, role string
		wantOK         bool
		wantErr        error
	}{
		{StatusPending, StatusUnderInspection, RoleEnvOfficer, true, nil},
		{StatusPending, StatusApproved, RoleEnvOfficer, false, ErrConflict},
		{StatusUnderInspection, StatusApproved, RoleEnvOfficer, true, nil},
		{StatusApproved, StatusPending, RoleAdmin, false, ErrConflict},
		{StatusExpired, StatusApproved, RoleAdmin, false, ErrConflict},
		{StatusRejected, StatusApproved, RoleAdmin, false, ErrConflict},
		{StatusRejected, StatusPending, RoleEnvOfficer, false, ErrForbidden},
		{StatusRejected, StatusPending, RoleAdmin, true, nil},
	}
	for _, tc := range cases {
		ok, err := isValidManualTransition(tc.from, tc.to, tc.role)
		if ok != tc.wantOK {
			t.Errorf("%s -> %s (%s): got ok=%v err=%v, want ok=%v", tc.from, tc.to, tc.role, ok, err, tc.wantOK)
		}
		if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
			t.Errorf("%s -> %s (%s): got err=%v, want %v", tc.from, tc.to, tc.role, err, tc.wantErr)
		}
	}
}

func TestServiceCreate_ForcesPendingAndValidatesInputs(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)
	actor := ActorContext{UserID: 7, Role: RoleEnvOfficer}

	siName := "සමනල මුද්‍රණාලය"
	created, replayed, err := svc.CreateCert(context.Background(), actor, CreateCertInput{
		BusinessName:     "Samanala Press",
		BusinessNameSi:   &siName,
		OwnerName:        "Nimal Perera",
		OwnerNIC:         "851234567v",
		ContactPhone:     "077-123 4567",
		Address:          "No. 42, Main Street, Balangoda",
		BusinessCategory: "Printing Services",
	})
	if err != nil {
		t.Fatalf("expected create to succeed, got %v", err)
	}
	if replayed {
		t.Fatal("expected replayed=false on first create")
	}
	if created.Status != StatusPending {
		t.Fatalf("expected status PENDING, got %s", created.Status)
	}
	if created.OwnerNIC != "851234567V" {
		t.Fatalf("expected normalized uppercase NIC, got %s", created.OwnerNIC)
	}
	if created.ContactPhone != "0771234567" {
		t.Fatalf("expected cleaned phone, got %s", created.ContactPhone)
	}
	if created.ValidityYears != 1 {
		t.Fatalf("expected default validity 1 year, got %d", created.ValidityYears)
	}
	if created.BusinessNameSi == nil || *created.BusinessNameSi != siName {
		t.Fatalf("expected Sinhala ZWJ name preserved, got %v", created.BusinessNameSi)
	}

	// Reject ZWJ-only invisible required string
	if _, err := sanitizeRequiredText("\u200d\u200d  ", 255, false, "business name"); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for ZWJ-only string, got %v", err)
	}

	// Reject bad NIC
	if _, _, err := svc.CreateCert(context.Background(), actor, CreateCertInput{
		BusinessName:     "Bad NIC Shop",
		OwnerName:        "Test",
		OwnerNIC:         "12345",
		ContactPhone:     "0771234567",
		Address:          "Balangoda",
		BusinessCategory: "Retail",
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for bad NIC, got %v", err)
	}

	// Reject unauthorized role
	if _, _, err := svc.CreateCert(context.Background(), ActorContext{UserID: 2, Role: "TEACHER"}, CreateCertInput{}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden for TEACHER role, got %v", err)
	}
}

func TestEnrichCertComputedFields_OverdueApprovedIsExpired(t *testing.T) {
	today := colomboToday()
	yesterday := today.AddDate(0, 0, -1)
	c := &EnvironmentalCert{Status: StatusApproved, ExpiryDate: &yesterday}
	enrichCertComputedFields(c, today)
	if !c.IsExpired || c.IsRenewalDue {
		t.Fatalf("expected IsExpired=true, IsRenewalDue=false for overdue APPROVED cert, got %+v", c)
	}
	in30 := today.AddDate(0, 0, 30)
	c2 := &EnvironmentalCert{Status: StatusApproved, ExpiryDate: &in30}
	enrichCertComputedFields(c2, today)
	if c2.IsExpired || !c2.IsRenewalDue {
		t.Fatalf("expected IsExpired=false, IsRenewalDue=true for cert expiring in 30d, got %+v", c2)
	}
}

func TestService_DaysAndRejectionValidation(t *testing.T) {
	repo := newMockRepo()
	repo.certs[1] = &EnvironmentalCert{ID: 1, Status: StatusPending}
	svc := NewService(repo)
	actor := ActorContext{UserID: 5, Role: RoleEnvOfficer}

	if _, err := svc.ListExpiringSoon(context.Background(), actor, 999999, 1, 20); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation for huge days parameter, got %v", err)
	}
	if _, err := svc.UpdateCertStatus(context.Background(), actor, 1, UpdateStatusInput{Status: StatusRejected}); !errors.Is(err, ErrValidation) {
		t.Fatalf("expected ErrValidation when rejecting without reason, got %v", err)
	}
}

func newTestApp(repo Repository) *fiber.App {
	app := fiber.New()
	api := app.Group("/api/v1")
	api.Use(func(c *fiber.Ctx) error {
		c.Locals("user_id", 10)
		c.Locals("role", RoleEnvOfficer)
		return c.Next()
	})
	h := NewHandler(NewService(repo))
	h.RegisterRoutes(api)
	return app
}

func TestHandler_RoutesValidationAndNoErrorLeak(t *testing.T) {
	repo := newMockRepo()
	repo.certs[1] = &EnvironmentalCert{ID: 1, RegistrationNo: "ENV-BAL-2027-0001", BusinessName: "Tea Factory", Status: StatusApproved}
	app := newTestApp(repo)

	// Static route /approved must not be swallowed by /:id
	req := httptest.NewRequest(http.MethodGet, "/api/v1/environmental-certs/approved", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /approved: expected 200, got %d", resp.StatusCode)
	}

	// Static route /expiring-soon rejects out-of-range days
	req = httptest.NewRequest(http.MethodGet, "/api/v1/environmental-certs/expiring-soon?days=400", nil)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET /expiring-soon?days=400: expected 400, got %d", resp.StatusCode)
	}

	// Negative or zero ID rejected with 400
	req = httptest.NewRequest(http.MethodGet, "/api/v1/environmental-certs/0", nil)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("GET /0: expected 400, got %d", resp.StatusCode)
	}

	// Hard delete disabled (405)
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/environmental-certs/1", nil)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE /1: expected 405, got %d", resp.StatusCode)
	}

	// Internal DB error must not leak details
	repo.returnErr = errors.New("pq: secret internal detail password=xyz")
	req = httptest.NewRequest(http.MethodGet, "/api/v1/environmental-certs/1", nil)
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("GET /1 DB error: expected 500, got %d", resp.StatusCode)
	}
	var body bytes.Buffer
	_, _ = body.ReadFrom(resp.Body)
	if strings.Contains(body.String(), "secret internal detail") {
		t.Fatalf("response leaked internal error detail: %s", body.String())
	}

	// Malformed create payload returns 400
	repo.returnErr = nil
	payload, _ := json.Marshal(map[string]any{"business_name": "X", "status": "APPROVED"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/environmental-certs/", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	resp, _ = app.Test(req)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST invalid payload: expected 400, got %d", resp.StatusCode)
	}
}
