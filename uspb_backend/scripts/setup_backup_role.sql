-- setup_backup_role.sql
-- Idempotent PostgreSQL superuser script to provision the dedicated read-only,
-- BYPASSRLS backup role (uspb_backup) on an existing USPB database.
--
-- Usage (run once as PostgreSQL superuser, connected to the target database):
--   psql -U postgres -d uspb_auth_db -f uspb_backend/scripts/setup_backup_role.sql
--
-- IMPORTANT: Replace 'CHANGE_ME_STRONG_BACKUP_PASSWORD' before running, or
-- immediately update it with:
--   ALTER ROLE uspb_backup WITH PASSWORD '<strong-random-password>';

\set ON_ERROR_STOP on

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'uspb_backup') THEN
        CREATE ROLE uspb_backup WITH LOGIN PASSWORD 'CHANGE_ME_STRONG_BACKUP_PASSWORD'
            NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION BYPASSRLS;
    END IF;
END
$$;

DO $$
BEGIN
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO uspb_backup', current_database());
END
$$;

GRANT USAGE ON SCHEMA public TO uspb_backup;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO uspb_backup;
GRANT SELECT ON ALL SEQUENCES IN SCHEMA public TO uspb_backup;

ALTER DEFAULT PRIVILEGES FOR ROLE uspb_app IN SCHEMA public
    GRANT SELECT ON TABLES TO uspb_backup;
ALTER DEFAULT PRIVILEGES FOR ROLE uspb_app IN SCHEMA public
    GRANT SELECT ON SEQUENCES TO uspb_backup;
