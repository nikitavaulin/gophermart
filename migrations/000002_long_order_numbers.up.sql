BEGIN;

DROP INDEX orders_user_uploaded_idx, orders_pending_idx;

ALTER TABLE orders DROP CONSTRAINT orders_pkey;
ALTER TABLE orders
    ADD COLUMN id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ALTER COLUMN number SET NOT NULL,
    ADD CONSTRAINT orders_number_excl EXCLUDE USING hash (number WITH =);

CREATE INDEX orders_user_uploaded_idx ON orders (user_id, uploaded_at DESC);
CREATE INDEX orders_pending_idx ON orders (uploaded_at)
    WHERE status IN ('NEW', 'PROCESSING');

ALTER TABLE withdrawals
    DROP CONSTRAINT withdrawals_order_number_key,
    ADD CONSTRAINT withdrawals_order_number_excl EXCLUDE USING hash (order_number WITH =);

COMMIT;
