-- What visitors ask, and what the AI costs. Separate from the sample data, which is replaced whole.
-- unpack_reader has no access here.

CREATE TABLE IF NOT EXISTS questions (
  id       text PRIMARY KEY,
  asked_at timestamptz NOT NULL DEFAULT now(),
  question text NOT NULL,
  plan     jsonb NOT NULL,
  answer   jsonb -- empty when asking back or refusing
);

-- Costs are in billionths of a US dollar. No question text, so these can be kept.
CREATE TABLE IF NOT EXISTS ai_calls (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  called_at     timestamptz NOT NULL DEFAULT now(),
  model         text NOT NULL,
  outcome       text NOT NULL CHECK (outcome IN ('ok', 'rejected', 'failed')),
  input_tokens  bigint NOT NULL,
  output_tokens bigint NOT NULL,
  cost_nanousd  bigint NOT NULL
);
CREATE INDEX IF NOT EXISTS ai_calls_by_time ON ai_calls (called_at);

-- What counts towards today's limits. Made for quick checks and emptied by scripts/reset-limits.sh;
-- ai_calls is the record of money spent.
CREATE TABLE IF NOT EXISTS daily_counts (
  day    date NOT NULL, -- Singapore
  name   text NOT NULL, -- visitor, address or spend
  who    text NOT NULL, -- a random id or a keyed hash; empty for spend
  amount bigint NOT NULL CHECK (amount >= 0),
  PRIMARY KEY (day, name, who)
);
