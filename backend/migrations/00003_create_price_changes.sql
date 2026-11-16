-- +goose Up
CREATE TABLE price_changes (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    item_id BIGINT NOT NULL REFERENCES items(id),
    old_price_cents INTEGER NOT NULL CHECK (old_price_cents >= 0),
    new_price_cents INTEGER NOT NULL CHECK (new_price_cents >= 0),
    changed_by TEXT NOT NULL,
    changed_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CONSTRAINT price_changes_price_differs CHECK (old_price_cents <> new_price_cents),
    CONSTRAINT price_changes_changed_by_not_empty CHECK (changed_by <> '')
);

CREATE INDEX price_changes_item_id_changed_at ON price_changes (item_id, changed_at);

-- +goose Down
DROP TABLE price_changes;
