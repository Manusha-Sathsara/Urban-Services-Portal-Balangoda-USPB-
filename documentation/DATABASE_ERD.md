# Database Entity-Relationship Diagram (ERD)

The PostgreSQL schema spans **16 tables** across migrations `000001` through `000009`.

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
