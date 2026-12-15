-- +goose Up
CREATE TABLE IF NOT EXISTS events (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    location    TEXT        NOT NULL DEFAULT '',
    image       TEXT        NOT NULL DEFAULT '',
    image_id    TEXT        NOT NULL DEFAULT '',
    user_id     BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    datetime    TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- GORM lama menamai kolomnya date_time.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_name = 'events' AND column_name = 'date_time'
    ) THEN
        ALTER TABLE events RENAME COLUMN date_time TO datetime;
    END IF;
END $$;
-- +goose StatementEnd

ALTER TABLE events DROP COLUMN IF EXISTS deleted_at;
UPDATE events SET datetime = NOW() WHERE datetime IS NULL;
UPDATE events SET created_at = NOW() WHERE created_at IS NULL;
UPDATE events SET updated_at = NOW() WHERE updated_at IS NULL;
ALTER TABLE events ALTER COLUMN datetime SET NOT NULL;
ALTER TABLE events ALTER COLUMN created_at SET DEFAULT NOW();
ALTER TABLE events ALTER COLUMN updated_at SET DEFAULT NOW();
ALTER TABLE events ALTER COLUMN created_at SET NOT NULL;
ALTER TABLE events ALTER COLUMN updated_at SET NOT NULL;
ALTER TABLE events ALTER COLUMN name SET NOT NULL;
ALTER TABLE events ALTER COLUMN description SET NOT NULL;
ALTER TABLE events ALTER COLUMN location SET NOT NULL;
ALTER TABLE events ALTER COLUMN image SET DEFAULT '';
ALTER TABLE events ALTER COLUMN image_id SET DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_events_user_id ON events (user_id);
CREATE INDEX IF NOT EXISTS idx_events_name_lower ON events (lower(name));
CREATE INDEX IF NOT EXISTS idx_events_description_lower ON events (lower(description));

-- +goose Down
DROP TABLE IF EXISTS events;
