-- +goose Up

-- The QR code on a table carries this random token. It is created on first use (or by rotating), so
-- existing tables need no backfill, and it can be replaced if a code leaks.
ALTER TABLE tables ADD COLUMN qr_token VARCHAR(64);
CREATE UNIQUE INDEX uq_tables_qr_token ON tables (qr_token) WHERE qr_token IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS uq_tables_qr_token;
ALTER TABLE tables DROP COLUMN IF EXISTS qr_token;
