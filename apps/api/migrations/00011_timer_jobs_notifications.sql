-- +goose Up

-- One row per alert a session is due to raise: a warning N minutes before the end, and the end itself.
-- PostgreSQL is the only scheduler: a worker polls the due rows (FOR UPDATE SKIP LOCKED), so several API instances
-- can run at once and a restart loses nothing. Extending a session cancels its pending rows and writes a new
-- generation; closing or cancelling it cancels them too.
CREATE TABLE session_timer_jobs (
    id                UUID PRIMARY KEY,
    restaurant_id     UUID NOT NULL REFERENCES restaurants(id),
    branch_id         UUID NOT NULL REFERENCES branches(id),
    dining_session_id UUID NOT NULL REFERENCES dining_sessions(id),
    kind              VARCHAR(10) NOT NULL,
    offset_minutes    INTEGER,
    generation        INTEGER NOT NULL,
    event_key         VARCHAR(120) NOT NULL,
    fire_at           TIMESTAMPTZ NOT NULL,
    status            VARCHAR(10) NOT NULL DEFAULT 'pending',
    note              VARCHAR(100),
    processed_at      TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_timer_jobs_kind CHECK (kind IN ('warning', 'expired')),
    CONSTRAINT chk_timer_jobs_status CHECK (status IN ('pending', 'fired', 'skipped', 'cancelled'))
);
-- The event key doubles as the idempotency key of the notification the job raises.
CREATE UNIQUE INDEX uq_timer_jobs_event_key ON session_timer_jobs (event_key);
CREATE INDEX idx_timer_jobs_due ON session_timer_jobs (fire_at) WHERE status = 'pending';
CREATE INDEX idx_timer_jobs_session ON session_timer_jobs (dining_session_id);

-- Things worth telling people about (as opposed to plain "state changed" signals). The id is a sequence, so a
-- screen that reconnects can ask for everything after the last id it saw.
CREATE TABLE notification_events (
    id                BIGSERIAL PRIMARY KEY,
    restaurant_id     UUID NOT NULL REFERENCES restaurants(id),
    branch_id         UUID NOT NULL REFERENCES branches(id),
    dining_session_id UUID REFERENCES dining_sessions(id),
    kind              VARCHAR(30) NOT NULL,
    event_key         VARCHAR(120) NOT NULL,
    payload           JSONB NOT NULL DEFAULT '{}',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_notification_kind CHECK (kind IN ('session.warning', 'session.expired', 'order.created'))
);
CREATE UNIQUE INDEX uq_notification_event_key ON notification_events (event_key);
CREATE INDEX idx_notification_branch_id ON notification_events (branch_id, id);

-- +goose Down
DROP TABLE IF EXISTS notification_events;
DROP TABLE IF EXISTS session_timer_jobs;
