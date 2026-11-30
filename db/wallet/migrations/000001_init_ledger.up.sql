BEGIN;

-- Debit or credit: only two possibilities - enum.
CREATE TYPE entry_direction AS ENUM ('debit', 'credit');

-- Accounts table: each account holds money: a user's wallet or a system 
-- account like a bank account where money deposits come from.
CREATE TABLE accounts (
    id  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- the user from the auth service that owns this account: NULL for system accounts
    owner_id  uuid,
    name      text NOT NULL CHECK (name <> ''),
    --  Does a separate currency table make sense?  For now, we just use a text field with a check constraint.
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    normal_balance entry_direction NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    -- why is this unique?
    UNIQUE (id, currency)
);

-- create index
CREATE INDEX accounts_owner_id_idx ON accounts (owner_id);

-- The Journal: one row per movement of money
CREATE TABLE transactions (
    id  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    description text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Add a idempotency key to the transactions table to prevent duplicate transactions later.

-- The ledger: One line of transaction each time an amount debited or credited to an account. 
CREATE TABLE entries (
    id bigint  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    transaction_id uuid NOT NULL REFERENCES transactions(id),
    account_id uuid NOT NULL,
    direction entry_direction NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    currency text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    -- an entry's currency must match its account's currency.
    FOREIGN KEY (account_id, currency) REFERENCES accounts(id, currency)
);

-- Postgres does not index foreign keys for us. 
CREATE INDEX entries_transaction_id_idx ON entries (transaction_id);
CREATE INDEX entries_account_id_idx ON entries (account_id);

-- A transaction must have entries, and its debits must be equal to its credits in every currency.
-- checked at COMMIT, once all entries have been added.
CREATE FUNCTION check_transaction_balanced() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    tx_id uuid;
BEGIN
    IF TG_TABLE_NAME = 'transactions' THEN
        tx_id := NEW.id;
    ELSE
        tx_id := NEW.transaction_id;
    END IF;

    IF NOT EXISTS (SELECT 1 FROM entries WHERE transaction_id = tx_id) THEN
        RAISE EXCEPTION 'Transaction % has no entries', tx_id
            USING ERRCODE = 'check_violation';
    END IF;

    IF EXISTS (
        SELECT 1 
        FROM entries 
        WHERE transaction_id = tx_id
        GROUP BY currency
        HAVING sum(CASE WHEN direction = 'debit' THEN amount ELSE -amount END) <> 0
    ) THEN 
        RAISE EXCEPTION 'Transaction % is not balanced', tx_id
            USING ERRCODE = 'check_violation';
    END IF;

    RETURN NULL;
END;
$$;

CREATE CONSTRAINT TRIGGER transaction_balanced
    AFTER INSERT ON transactions
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION check_transaction_balanced();

CREATE CONSTRAINT TRIGGER entries_balanced
    AFTER INSERT ON entries
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION check_transaction_balanced();

-- TODO: The ledger is append only
CREATE FUNCTION forbid_ledger_update() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '% is append-only, please post a reversing transaction instead', TG_TABLE_NAME
        USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE TRIGGER transactions_append_only
    BEFORE UPDATE OR DELETE ON transactions
    FOR EACH ROW EXECUTE FUNCTION forbid_ledger_update();

CREATE TRIGGER entries_append_only
    BEFORE UPDATE OR DELETE ON entries
    FOR EACH ROW EXECUTE FUNCTION forbid_ledger_update();

-- Balances are derived from entries, never stored.
CREATE VIEW account_balances AS
SELECT
    a.id as account_id,
    a.name,
    a.currency,
    coalesce(sum(
        CASE WHEN e.direction = a.normal_balance THEN e.amount ELSE -e.amount END
    ),0)::bigint as balance
FROM accounts a
LEFT JOIN entries e ON a.id = e.account_id
GROUP BY a.id;

COMMIT;

