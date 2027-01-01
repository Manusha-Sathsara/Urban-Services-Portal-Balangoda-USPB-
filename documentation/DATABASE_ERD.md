# Database Entity-Relationship Diagram (ERD)

The PostgreSQL schema spans migrations `000001` through `000011` (including `000002_auth_security_and_rls`, `000002_garbage_fee_schema`, `000010_school_payouts`, and `000011_backups_system`).

---

## 1. Identity, Security & School Registry

```mermaid
erDiagram
    schools {
        uuid id PK
        varchar name
        varchar code UK
        varchar district
        varchar address
        varchar contact_phone
        boolean is_active
    }

    users {
        uuid id PK
        varchar username UK
        varchar full_name
        varchar email
        varchar phone
        varchar password_hash
        varchar role
        uuid assigned_school_id FK
        boolean must_change_password
        boolean is_active
        int failed_login_attempts
        timestamp locked_until
    }

    auth_sessions {
        uuid id PK
        uuid user_id FK
        varchar refresh_token_hash
        boolean is_revoked
        timestamp expires_at
    }

    audit_logs {
        uuid id PK
        uuid user_id FK
        varchar action
        varchar resource
        text details
        varchar ip_address
        timestamp created_at
    }

    school_classes {
        uuid id PK
        uuid school_id FK
        varchar name
        varchar grade_level
        boolean is_active
        timestamp created_at
    }

    schools ||--o{ users : "assigned_school_id"
    schools ||--o{ school_classes : "has classes"
    users ||--o{ auth_sessions : "owns"
    users ||--o{ audit_logs : "triggers"
```

---

## 2. School Waste Rewards Ledger, Categories & Badges

```mermaid
erDiagram
    schools ||--o{ students : "enrolls"
    school_classes ||--o{ students : "groups"
    students ||--o{ waste_collections : "submits"
    waste_collections ||--o{ waste_collection_items : "contains"
    garbage_categories ||--o{ waste_collection_items : "categorizes"
    garbage_categories ||--o{ category_rate_history : "audits"

    students ||--o{ reward_payouts : "receives"
    students ||--o{ point_transactions : "ledger entries"

    badge_definitions ||--o{ badge_threshold_history : "audits"
    badge_definitions ||--o{ student_badge_awards : "grants"
    students ||--o{ student_badge_awards : "earns"
    student_badge_awards ||--o{ badge_award_audit_logs : "logs"

    students {
        uuid id PK
        uuid school_id FK
        uuid class_id FK
        varchar admission_number
        varchar full_name
        varchar grade_class
        int total_earned_points
        int total_redeemed_points
        int available_points
        boolean is_active
    }

    garbage_categories {
        uuid id PK
        varchar name
        varchar code UK
        numeric points_per_kg
        varchar unit
        boolean is_active
    }

    waste_collections {
        uuid id PK
        uuid school_id FK
        uuid student_id FK
        uuid recorded_by FK
        int total_points_awarded
        varchar idempotency_key UK
    }

    reward_payouts {
        uuid id PK
        uuid school_id FK
        uuid student_id FK
        uuid processed_by FK
        int points_redeemed
        numeric cash_amount_lkr
        varchar idempotency_key UK
    }

    point_transactions {
        uuid id PK
        uuid school_id FK
        uuid student_id FK
        varchar tx_type
        int points_delta
        int balance_after
        varchar reference_type
        uuid reference_id
    }

    badge_definitions {
        uuid id PK
        varchar name
        int required_points
        varchar measurement_basis
        boolean is_active
    }

    student_badge_awards {
        uuid id PK
        uuid student_id FK
        uuid badge_id FK
        int points_at_award
        timestamp awarded_at
    }
```

---

## 3. Backups & Schema Migration Tracking (`000011_backups_system`)

Both `backup_settings` and `backup_records` enforce `ENABLE` + `FORCE ROW LEVEL SECURITY` restricted strictly to `current_setting('app.current_role', true) = 'ADMIN'`. `schema_migrations` is created and managed by `deploy/scripts/migrate.sh` and `internal/modules/backups/migrator.go`.

```mermaid
erDiagram
    users ||--o{ backup_settings : "updated_by"
    users ||--o{ backup_records : "created_by"

    backup_settings {
        int id PK "singleton CHECK (id = 1)"
        boolean schedule_enabled
        varchar cron_expr
        int daily_keep
        int weekly_keep
        int monthly_keep
        int min_keep
        boolean offsite_enabled
        boolean alert_email_enabled
        int alert_stale_hours
        timestamptz last_alert_sent_at
        varchar last_alert_key
        int updated_by FK
        timestamptz updated_at
    }

    backup_records {
        uuid id PK
        varchar filename UK
        varchar trigger_type
        varchar status
        boolean encrypted
        varchar key_fingerprint
        bigint plain_size_bytes
        bigint enc_size_bytes
        char plain_sha256
        char enc_sha256
        boolean includes_files
        varchar pg_version
        int schema_table_count
        boolean local_present
        varchar offsite_status
        varchar offsite_key
        int offsite_attempts
        text last_error
        timestamptz verified_at
        int created_by FK
        timestamptz created_at
        timestamptz completed_at
        timestamptz deleted_at
    }

    schema_migrations {
        text filename PK
        timestamptz applied_at
    }

    garbage_fee_categories {
        int id PK
        varchar english_name UK
        varchar sinhala_name
        numeric price
        varchar formatted_price
    }

    garbage_fee_sequences {
        varchar seq_type PK
        int fee_year PK
        int last_val
    }

    businesses {
        varchar id PK
        varchar registration_number UK
        varchar business_name
        varchar owner_name
        varchar owner_id_number
        varchar business_type
        varchar category_sinhala_name
        int category_id FK
        numeric price
        text fee_override_reason
        varchar ward
        text address
        varchar contact_number
        varchar status
        int created_by FK
        int updated_by FK
        timestamptz created_at
        timestamptz updated_at
    }

    garbage_fee_payments {
        varchar id PK
        varchar business_id FK
        varchar business_name
        varchar registration_number
        varchar business_type
        int fee_year
        numeric amount
        varchar status
        date payment_date
        varchar receipt_number
        text notes
        text fee_override_reason
        varchar idempotency_key
        boolean is_reversed
        timestamptz reversed_at
        int reversed_by FK
        text reversal_reason
        int created_by FK
        int updated_by FK
        timestamptz created_at
        timestamptz updated_at
    }

    garbage_fee_categories ||--o{ businesses : "classifies"
    businesses ||--o{ garbage_fee_payments : "billed (RESTRICT)"
```
