CREATE TABLE IF NOT EXISTS customers (
    id         BIGSERIAL PRIMARY KEY,
    shop_phone TEXT NOT NULL,
    name       TEXT NOT NULL,
    name_key   TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (shop_phone, name_key)
);

CREATE TABLE IF NOT EXISTS entries (
    id            BIGSERIAL PRIMARY KEY,
    customer_id   BIGINT NOT NULL REFERENCES customers(id),
    kind          TEXT NOT NULL CHECK (kind IN ('credit', 'payment')),
    amount_santim BIGINT NOT NULL CHECK (amount_santim > 0),
    item          TEXT NOT NULL DEFAULT '',
    quantity      DOUBLE PRECISION NOT NULL DEFAULT 0,
    unit          TEXT NOT NULL DEFAULT '',
    call_id       TEXT NOT NULL,
    turn          INT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    voided_at     TIMESTAMPTZ,
    UNIQUE (call_id, turn)
);

CREATE INDEX IF NOT EXISTS entries_customer ON entries (customer_id) WHERE voided_at IS NULL;
