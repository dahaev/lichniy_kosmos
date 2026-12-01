-- Slice 10: files (ARCHITECTURE_MVP_v2 §7.2, §14). The PDF cache: a rendered
-- atlas in the blob store, keyed by the template version and the hash of its
-- inputs. TXT is never stored; the PNG stays in generation.illustrations.

-- +goose Up
CREATE TABLE artifacts.order_artifacts (
    order_id         uuid NOT NULL,
    kind             text NOT NULL CHECK (kind IN ('pdf')),
    template_version text NOT NULL,
    input_sha256     text NOT NULL,
    blob_sha256      text NOT NULL,
    size_bytes       integer NOT NULL CHECK (size_bytes > 0),
    created_at       timestamptz NOT NULL,
    PRIMARY KEY (order_id, kind, template_version)
);

-- +goose Down
DROP TABLE artifacts.order_artifacts;
