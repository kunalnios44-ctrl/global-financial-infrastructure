CREATE TABLE IF NOT EXISTS ledger_transactions (
    id TEXT PRIMARY KEY,
    idempotency_key TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS ledger_postings (
    transaction_id TEXT NOT NULL REFERENCES ledger_transactions(id) ON DELETE RESTRICT,
    posting_index INTEGER NOT NULL CHECK (posting_index >= 0),
    account_id TEXT NOT NULL CHECK (length(trim(account_id)) > 0),
    currency CHAR(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    amount_minor_units BIGINT NOT NULL CHECK (amount_minor_units <> 0),
    PRIMARY KEY (transaction_id, posting_index)
);

CREATE INDEX IF NOT EXISTS ledger_postings_account_currency_idx
    ON ledger_postings (account_id, currency);
