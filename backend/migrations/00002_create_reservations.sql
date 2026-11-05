-- +goose Up
CREATE TABLE reservations (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id TEXT UNIQUE NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    updated_at TIMESTAMPTZ DEFAULT now() NOT NULL,
    CONSTRAINT reservations_status_valid CHECK (status IN ('pending', 'confirmed', 'released'))
);

CREATE TABLE reservation_lines (
    reservation_id BIGINT NOT NULL REFERENCES reservations(id) ON DELETE CASCADE,
    item_id        BIGINT NOT NULL REFERENCES items(id),
    quantity       INTEGER NOT NULL,
    PRIMARY KEY (reservation_id, item_id),
    CONSTRAINT reservation_lines_quantity_positive CHECK (quantity > 0)
);

-- +goose Down
DROP TABLE reservation_lines;
DROP TABLE reservations;
