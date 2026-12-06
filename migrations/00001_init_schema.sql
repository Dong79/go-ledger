-- +goose Up
CREATE TABLE accounts (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    currency       CHAR(3)     NOT NULL,
    balance        BIGINT      NOT NULL DEFAULT 0,          -- minor units (cents)
    allow_negative BOOLEAN     NOT NULL DEFAULT FALSE,      -- true only for system accounts
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT balance_non_negative CHECK (allow_negative OR balance >= 0)
);

CREATE TABLE transfers (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    from_account_id BIGINT      NOT NULL REFERENCES accounts(id),
    to_account_id   BIGINT      NOT NULL REFERENCES accounts(id),
    amount          BIGINT      NOT NULL,
    currency        CHAR(3)     NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT amount_positive   CHECK (amount > 0),
    CONSTRAINT distinct_accounts CHECK (from_account_id <> to_account_id),
    CONSTRAINT valid_status      CHECK (status IN ('pending', 'posted', 'failed', 'reversed'))
);

CREATE TABLE postings (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    transfer_id BIGINT      NOT NULL REFERENCES transfers(id),
    account_id  BIGINT      NOT NULL REFERENCES accounts(id),
    amount      BIGINT      NOT NULL,                      -- signed: negative = debit, positive = credit
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT amount_non_zero CHECK (amount <> 0)
);

CREATE INDEX postings_account_id_idx  ON postings(account_id);
CREATE INDEX postings_transfer_id_idx ON postings(transfer_id);

-- Append-only: reject any UPDATE or DELETE on postings.
-- +goose StatementBegin
CREATE FUNCTION reject_posting_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'postings are append-only: % is not allowed', TG_OP;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER postings_append_only
    BEFORE UPDATE OR DELETE ON postings
    FOR EACH ROW EXECUTE FUNCTION reject_posting_mutation();

-- +goose Down
DROP TRIGGER IF EXISTS postings_append_only ON postings;
DROP FUNCTION IF EXISTS reject_posting_mutation();
DROP TABLE IF EXISTS postings;
DROP TABLE IF EXISTS transfers;
DROP TABLE IF EXISTS accounts;