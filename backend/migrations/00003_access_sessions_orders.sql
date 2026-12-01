-- Slices 5 and 6: codes and entitlements, code sessions, orders and the
-- generation queue entry (ARCHITECTURE_MVP_v2 §7.2, §10, §11, §13).
-- Lock order for every operation: codes → entitlements → orders → generation.steps (§7.3).

-- +goose Up
CREATE TABLE audit.events (
    id           uuid PRIMARY KEY,
    actor        text NOT NULL,
    action       text NOT NULL,
    subject_type text NOT NULL,
    subject_id   text NOT NULL,
    data         jsonb NOT NULL DEFAULT '{}'::jsonb,
    at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX events_subject_idx ON audit.events (subject_type, subject_id);

CREATE TABLE access.code_batches (
    id              uuid PRIMARY KEY,
    label           text NOT NULL,
    product         text NOT NULL,
    size            integer NOT NULL CHECK (size BETWEEN 1 AND 500),
    state           text NOT NULL CHECK (state IN ('prepared', 'issued')),
    idempotency_key text NOT NULL,
    created_by      text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    issued_at       timestamptz,
    CONSTRAINT code_batches_idempotency_key_key UNIQUE (idempotency_key)
);

CREATE TABLE access.codes (
    id             uuid PRIMARY KEY,
    batch_id       uuid NOT NULL REFERENCES access.code_batches (id),
    lookup_hmac    bytea NOT NULL,
    ciphertext     bytea NOT NULL,
    nonce          bytea NOT NULL,
    mask           text NOT NULL,
    state          text NOT NULL CHECK (state IN ('prepared', 'issued', 'blocked')),
    blocked_reason text,
    key_version    text NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT codes_lookup_hmac_key UNIQUE (lookup_hmac)
);
CREATE INDEX codes_batch_idx ON access.codes (batch_id);

CREATE TABLE access.entitlements (
    id                uuid PRIMARY KEY,
    product           text NOT NULL,
    source            text NOT NULL CHECK (source IN ('code')),
    code_id           uuid NOT NULL REFERENCES access.codes (id),
    account_id        uuid,
    state             text NOT NULL CHECK (state IN ('available', 'consumed', 'blocked')),
    consumed_order_id uuid,
    created_at        timestamptz NOT NULL DEFAULT now(),
    claimed_at        timestamptz,
    consumed_at       timestamptz,
    CONSTRAINT entitlements_code_id_key UNIQUE (code_id),
    CONSTRAINT entitlements_consumed_order_id_key UNIQUE (consumed_order_id),
    CONSTRAINT entitlements_consumed_order CHECK ((state = 'consumed') = (consumed_order_id IS NOT NULL))
);

CREATE TABLE identity.sessions (
    id             uuid PRIMARY KEY,
    token_hash     bytea NOT NULL,
    kind           text NOT NULL CHECK (kind IN ('account', 'code')),
    account_id     uuid,
    entitlement_id uuid REFERENCES access.entitlements (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    last_seen_at   timestamptz NOT NULL DEFAULT now(),
    expires_at     timestamptz NOT NULL,
    revoked_at     timestamptz,
    CONSTRAINT sessions_token_hash_key UNIQUE (token_hash),
    CONSTRAINT sessions_subject CHECK (
        (kind = 'code' AND entitlement_id IS NOT NULL AND account_id IS NULL) OR
        (kind = 'account' AND account_id IS NOT NULL AND entitlement_id IS NULL))
);
CREATE INDEX sessions_entitlement_idx ON identity.sessions (entitlement_id) WHERE revoked_at IS NULL;

CREATE TABLE orders.orders (
    id                  uuid PRIMARY KEY,
    entitlement_id      uuid NOT NULL REFERENCES access.entitlements (id),
    product             text NOT NULL,
    idempotency_scope   text NOT NULL,
    idempotency_key     text NOT NULL,
    request_fingerprint bytea NOT NULL,
    profile             jsonb NOT NULL,
    place               jsonb NOT NULL,
    chart               jsonb NOT NULL,
    chart_version       text NOT NULL,
    consent_version     text NOT NULL,
    consent_accepted_at timestamptz NOT NULL,
    created_at          timestamptz NOT NULL,
    CONSTRAINT orders_entitlement_id_key UNIQUE (entitlement_id),
    CONSTRAINT orders_idempotency_key UNIQUE (idempotency_scope, idempotency_key)
);

CREATE TABLE generation.jobs (
    order_id      uuid PRIMARY KEY REFERENCES orders.orders (id),
    input         jsonb NOT NULL,
    input_version text NOT NULL,
    enabled       boolean NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE generation.steps (
    id              uuid PRIMARY KEY,
    order_id        uuid NOT NULL REFERENCES generation.jobs (order_id),
    kind            text NOT NULL CHECK (kind IN ('reading', 'illustration')),
    state           text NOT NULL CHECK (state IN ('pending', 'queued', 'running', 'succeeded',
                                                   'failed_retryable', 'paused', 'needs_review')),
    attempts        integer NOT NULL DEFAULT 0,
    run_after       timestamptz NOT NULL DEFAULT now(),
    lease_owner     text,
    lease_until     timestamptz,
    last_error_code text,
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT steps_order_kind_key UNIQUE (order_id, kind)
);
CREATE INDEX steps_queue_idx ON generation.steps (state, run_after) WHERE state = 'queued';

-- Attempt counters that survive restarts: code login per IP and globally (§10.3, §18).
CREATE TABLE ops.rate_counters (
    key          bytea NOT NULL,
    window_start timestamptz NOT NULL,
    count        integer NOT NULL,
    PRIMARY KEY (key, window_start)
);

-- +goose Down
DROP TABLE ops.rate_counters;
DROP TABLE generation.steps;
DROP TABLE generation.jobs;
DROP TABLE orders.orders;
DROP TABLE identity.sessions;
DROP TABLE access.entitlements;
DROP TABLE access.codes;
DROP TABLE access.code_batches;
DROP TABLE audit.events;
