-- What visitors ask, and what the AI costs. Separate from the sample data, which is replaced whole.
-- unpack_reader has no access here.

CREATE TABLE IF NOT EXISTS questions (
  id       text PRIMARY KEY,
  asked_at timestamptz NOT NULL DEFAULT now(),
  question text NOT NULL,
  plan     jsonb NOT NULL,
  answer   jsonb -- empty when asking back or refusing
);

-- For a follow-up, the id of the answer it was asked from.
ALTER TABLE questions ADD COLUMN IF NOT EXISTS after text;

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

-- The last trace in Langfuse of each question that was answered. Example questions have one too.
CREATE TABLE IF NOT EXISTS traces (
  question_id text PRIMARY KEY,
  trace_id    text NOT NULL,
  traced_at   timestamptz NOT NULL DEFAULT now()
);

-- "Was this right?" One vote for each visitor and answer.
CREATE TABLE IF NOT EXISTS votes (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- also the id of the score in Langfuse, which must not name the visitor
  question_id text NOT NULL,
  visitor     text NOT NULL, -- the random id in their cookie
  yes         boolean NOT NULL,
  comment     text NOT NULL,
  voted_at    timestamptz NOT NULL DEFAULT now(),
  sent        boolean NOT NULL DEFAULT false, -- whether Langfuse has it
  UNIQUE (question_id, visitor)
);

-- What "Find out why" found for an answer. Saved once for everyone.
CREATE TABLE IF NOT EXISTS reasons (
  answer_id text PRIMARY KEY,
  found_at  timestamptz NOT NULL DEFAULT now(),
  reason    jsonb NOT NULL
);
