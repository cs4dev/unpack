-- Added after the rows, which is much faster than checking them one by one.
ALTER TABLE orders
  ADD PRIMARY KEY (id),
  ADD CHECK (service IN ('food', 'groceries')),
  ADD CHECK (status IN ('delivered', 'cancelled')),
  ADD CHECK (item_cents > 0 AND voucher_cents >= 0 AND refund_cents >= 0 AND voucher_cents + refund_cents <= item_cents),
  ADD CHECK ((refund_cents > 0) = (refunded_at IS NOT NULL)),
  ADD FOREIGN KEY (seller_id) REFERENCES sellers,
  ADD FOREIGN KEY (district) REFERENCES districts;
CREATE INDEX ON orders (district, service, placed_at);

ALTER TABLE hours_online
  ADD PRIMARY KEY (seller_id, day),
  ADD CHECK (minutes BETWEEN 0 AND 1440),
  ADD FOREIGN KEY (seller_id) REFERENCES sellers;

ALTER TABLE stock_checks
  ADD PRIMARY KEY (seller_id, day, product),
  ADD FOREIGN KEY (seller_id) REFERENCES sellers;

CREATE INDEX ON notes USING gin (words);
CREATE INDEX ON notes USING gin (sellers);
CREATE INDEX ON notes (district, written_at);
