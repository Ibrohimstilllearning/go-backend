-- +goose Up
CREATE TABLE IF NOT EXISTS bookings (
    id           BIGSERIAL PRIMARY KEY,
    booking_code TEXT        NOT NULL,
    phone_number TEXT        NOT NULL,
    user_id      BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_id     BIGINT      NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_bookings_user_event UNIQUE (user_id, event_id)
);

-- Schema lama punya unique index partial (WHERE deleted_at IS NULL).
DROP INDEX IF EXISTS idx_booking_user_event;
ALTER TABLE bookings DROP COLUMN IF EXISTS deleted_at;
UPDATE bookings SET created_at = NOW() WHERE created_at IS NULL;
UPDATE bookings SET updated_at = NOW() WHERE updated_at IS NULL;
ALTER TABLE bookings ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE bookings ALTER COLUMN updated_at SET DEFAULT NOW();
ALTER TABLE bookings ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE bookings ALTER COLUMN updated_at SET NOT NULL;

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'uq_bookings_user_event'
    ) THEN
        ALTER TABLE bookings ADD CONSTRAINT uq_bookings_user_event UNIQUE (user_id, event_id);
    END IF;
END $$;
-- +goose StatementEnd

CREATE INDEX IF NOT EXISTS idx_bookings_user_id ON bookings (user_id);
CREATE INDEX IF NOT EXISTS idx_bookings_event_id ON bookings (event_id);

-- +goose Down
DROP TABLE IF EXISTS bookings;
