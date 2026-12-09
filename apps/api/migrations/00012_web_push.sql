-- +goose Up
CREATE TABLE push_subscriptions (
    id                UUID PRIMARY KEY,
    restaurant_id     UUID NOT NULL REFERENCES restaurants(id),
    branch_id         UUID NOT NULL REFERENCES branches(id),
    dining_session_id UUID NOT NULL REFERENCES dining_sessions(id),
    endpoint          TEXT NOT NULL UNIQUE,
    p256dh            TEXT NOT NULL,
    auth              TEXT NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_push_subscriptions_session ON push_subscriptions (dining_session_id);

-- The delivery log and the send queue in one. subscription_id has no foreign key: dead subscriptions are
-- deleted, their log stays.
CREATE TABLE notification_deliveries (
    id                    BIGSERIAL PRIMARY KEY,
    notification_event_id BIGINT NOT NULL REFERENCES notification_events(id) ON DELETE CASCADE,
    subscription_id       UUID NOT NULL,
    dining_session_id     UUID NOT NULL,
    channel               TEXT NOT NULL DEFAULT 'web_push',
    status                TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'gone')),
    attempt_count         INT NOT NULL DEFAULT 0,
    next_attempt_at       TIMESTAMPTZ NOT NULL,
    sent_at               TIMESTAMPTZ,
    error_message         TEXT,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (notification_event_id, subscription_id)
);
CREATE INDEX idx_notification_deliveries_due ON notification_deliveries (next_attempt_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE notification_deliveries;
DROP TABLE push_subscriptions;
