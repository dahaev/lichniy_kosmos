-- Slice 8: generation worker with MockProvider (ARCHITECTURE_MVP_v2 §13, §14).
-- Paid-call reservations, accepted texts and illustrations, global queue pause.

-- +goose Up
CREATE TABLE generation.provider_calls (
    id             uuid PRIMARY KEY,
    step_id        uuid NOT NULL REFERENCES generation.steps (id),
    purpose        text NOT NULL CHECK (purpose IN ('reading', 'expansion', 'illustration')),
    provider       text NOT NULL,
    model          text NOT NULL,
    request_sha256 bytea NOT NULL,
    state          text NOT NULL CHECK (state IN ('started', 'succeeded', 'failed_definitive', 'uncertain')),
    error_code     text,
    raw_sha256     text,
    started_at     timestamptz NOT NULL,
    finished_at    timestamptz
);
CREATE INDEX provider_calls_step_idx ON generation.provider_calls (step_id, started_at);

-- Accepted text: the full provider document (with visual concept, symbols and
-- indicator references); the client reads only summary, sections and questions.
CREATE TABLE generation.readings (
    order_id       uuid PRIMARY KEY REFERENCES generation.jobs (order_id),
    schema_version text NOT NULL,
    word_count     integer NOT NULL CHECK (word_count > 0),
    content        jsonb NOT NULL,
    created_at     timestamptz NOT NULL
);

-- Accepted illustration: a content-addressed PNG in the blob store.
CREATE TABLE generation.illustrations (
    order_id    uuid PRIMARY KEY REFERENCES generation.jobs (order_id),
    blob_sha256 text NOT NULL,
    width       integer NOT NULL,
    height      integer NOT NULL,
    created_at  timestamptz NOT NULL
);

-- Global pause after a provider configuration refusal (§13.4, §13.7): one row.
CREATE TABLE generation.queue_state (
    id         boolean PRIMARY KEY DEFAULT true CHECK (id),
    paused     boolean NOT NULL,
    reason     text,
    updated_at timestamptz NOT NULL
);
INSERT INTO generation.queue_state (paused, updated_at) VALUES (false, now());

CREATE INDEX steps_running_idx ON generation.steps (lease_until) WHERE state = 'running';

-- +goose Down
DROP INDEX generation.steps_running_idx;
DROP TABLE generation.queue_state;
DROP TABLE generation.illustrations;
DROP TABLE generation.readings;
DROP TABLE generation.provider_calls;
