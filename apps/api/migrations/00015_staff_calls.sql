-- +goose Up

-- A guest asks for staff ("staff") or for the bill ("bill"). One open call per session and reason: pressing
-- again while it waits changes nothing. A call is open until a staff member acknowledges it; calls of a session
-- that has ended are ignored when listing.
CREATE TABLE staff_calls (
    id                UUID PRIMARY KEY,
    restaurant_id     UUID NOT NULL REFERENCES restaurants(id),
    branch_id         UUID NOT NULL REFERENCES branches(id),
    dining_session_id UUID NOT NULL REFERENCES dining_sessions(id),
    reason            VARCHAR(10) NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    acknowledged_at   TIMESTAMPTZ,
    acknowledged_by   UUID REFERENCES users(id),
    CONSTRAINT chk_staff_call_reason CHECK (reason IN ('staff', 'bill')),
    CONSTRAINT chk_staff_call_ack CHECK ((acknowledged_at IS NULL) = (acknowledged_by IS NULL))
);
CREATE UNIQUE INDEX uq_staff_calls_open ON staff_calls (dining_session_id, reason) WHERE acknowledged_at IS NULL;
CREATE INDEX idx_staff_calls_branch ON staff_calls (branch_id, created_at);

ALTER TABLE notification_events DROP CONSTRAINT chk_notification_kind;
ALTER TABLE notification_events ADD CONSTRAINT chk_notification_kind
    CHECK (kind IN ('session.warning', 'session.expired', 'order.created', 'staff.call'));

-- +goose Down
DELETE FROM notification_events WHERE kind = 'staff.call';
ALTER TABLE notification_events DROP CONSTRAINT chk_notification_kind;
ALTER TABLE notification_events ADD CONSTRAINT chk_notification_kind
    CHECK (kind IN ('session.warning', 'session.expired', 'order.created'));
DROP TABLE IF EXISTS staff_calls;
