CREATE SCHEMA IF NOT EXISTS ding;
CREATE TABLE IF NOT EXISTS ding.state (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 session bytea, snapshot jsonb, revision bigint NOT NULL DEFAULT 0
);
INSERT INTO ding.state(singleton) VALUES(true) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS ding.history (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 observed_at timestamptz NOT NULL,
 families jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS history_time ON ding.history(observed_at DESC);
CREATE TABLE IF NOT EXISTS ding.reports (
 family text NOT NULL, subject text NOT NULL, metric text NOT NULL, period text NOT NULL,
 fetched_at timestamptz NOT NULL DEFAULT now(), payload jsonb NOT NULL,
 PRIMARY KEY(family,subject,metric,period)
);
CREATE TABLE IF NOT EXISTS ding.commands (
 request_id uuid PRIMARY KEY, device text NOT NULL, action text NOT NULL,
 portions integer NOT NULL, sent_at timestamptz NOT NULL DEFAULT now(),
 outcome text NOT NULL DEFAULT 'unknown'
);
CREATE INDEX IF NOT EXISTS commands_device_time ON ding.commands(device,sent_at DESC);
CREATE TABLE IF NOT EXISTS ding.notifications (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton), config bytea
);
INSERT INTO ding.notifications(singleton) VALUES(true) ON CONFLICT DO NOTHING;
