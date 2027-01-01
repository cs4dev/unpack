-- The sample data. Loading creates these in an empty schema and then swaps it in.

CREATE TABLE build (
  set_name text NOT NULL,
  version  text NOT NULL
);

-- Data for a district is complete before complete_until.
CREATE TABLE districts (
  name           text PRIMARY KEY,
  complete_until timestamptz NOT NULL
);

CREATE TABLE sellers (
  id       integer PRIMARY KEY,
  name     text NOT NULL UNIQUE,
  service  text NOT NULL CHECK (service IN ('food', 'groceries')),
  district text NOT NULL REFERENCES districts,
  lat      double precision NOT NULL,
  lon      double precision NOT NULL
);

-- Money is in cents. seller_id is empty for orders that arrived without a seller.
-- delivery_minutes is empty for pick-up and cancelled orders.
CREATE TABLE orders (
  id               integer NOT NULL,
  service          text NOT NULL,
  seller_id        integer,
  district         text NOT NULL,
  placed_at        timestamptz NOT NULL,
  -- The Singapore day. Stored, because working it out for millions of orders in each query is slow.
  day              date NOT NULL GENERATED ALWAYS AS ((placed_at AT TIME ZONE 'Asia/Singapore')::date) STORED,
  status           text NOT NULL,
  item_cents       integer NOT NULL,
  voucher_cents    integer NOT NULL,
  refund_cents     integer NOT NULL,
  refunded_at      timestamptz,
  delivery_minutes integer,
  is_test          boolean NOT NULL
);

CREATE TABLE hours_online (
  seller_id integer NOT NULL,
  day       date NOT NULL,
  minutes   integer NOT NULL
);

-- What people wrote. sellers are the names of those a note is about.
CREATE TABLE notes (
  id         integer PRIMARY KEY,
  written_at timestamptz NOT NULL,
  source     text NOT NULL CHECK (source IN ('incident_log', 'operations_log', 'seller')),
  district   text NOT NULL REFERENCES districts,
  sellers    text[] NOT NULL,
  title      text NOT NULL,
  body       text NOT NULL,
  words      tsvector NOT NULL GENERATED ALWAYS AS (to_tsvector('english', title || ' ' || body)) STORED
);

CREATE TABLE stock_checks (
  seller_id    integer NOT NULL,
  product      integer NOT NULL,
  day          date NOT NULL,
  out_of_stock boolean NOT NULL
);
