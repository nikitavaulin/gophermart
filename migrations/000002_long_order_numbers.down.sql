BEGIN;

DROP INDEX orders_user_uploaded_idx, orders_pending_idx;

ALTER TABLE orders
    DROP CONSTRAINT orders_number_excl,
    DROP COLUMN id;
ALTER TABLE orders ADD PRIMARY KEY (number);

CREATE INDEX orders_user_uploaded_idx ON orders (user_id, uploaded_at DESC, number);
CREATE INDEX orders_pending_idx ON orders (uploaded_at, number)
    WHERE status IN ('NEW', 'PROCESSING');

ALTER TABLE withdrawals
    DROP CONSTRAINT withdrawals_order_number_excl,
    ADD UNIQUE (order_number);

COMMIT;
