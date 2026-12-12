CREATE TABLE IF NOT EXISTS orders (
 id text PRIMARY KEY,
 amount bigint NOT NULL CHECK (amount > 0),
 currency text NOT NULL
);
INSERT INTO orders VALUES
 ('order-1',150000,'RUB'),('order-2',250000,'RUB'),('order-3',9900,'RUB'),('order-4',300000,'RUB'),
 ('order-5',370000,'RUB'),('order-6',19800,'RUB'),('order-7',460000,'RUB')
ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS payments (
 id text PRIMARY KEY,
 order_id text NOT NULL UNIQUE REFERENCES orders(id),
 idem_key text NOT NULL UNIQUE,
 amount bigint NOT NULL CHECK (amount > 0),
 currency text NOT NULL,
 status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','retry','succeeded','failed','review')),
 attempts integer NOT NULL DEFAULT 0,
 provider_id text NOT NULL DEFAULT '',
 last_error text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
-- Transactional outbox: durable tasks, created in the same transaction as payments.
CREATE TABLE IF NOT EXISTS outbox (
 payment_id text PRIMARY KEY REFERENCES payments(id),
 available_at timestamptz NOT NULL DEFAULT now()
);
-- This schema belongs only to the mock external provider.
CREATE SCHEMA IF NOT EXISTS provider;
CREATE TABLE IF NOT EXISTS provider.charges (
 idem_key text PRIMARY KEY,
 charge_id text NOT NULL UNIQUE,
 amount bigint NOT NULL,
 currency text NOT NULL,
 status text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
