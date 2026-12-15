package store

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ---------- helpers ----------

// testPool connects to the database in DATABASE_URL, or skips the test if it is not set.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// testTx starts a transaction that is always rolled back, so tests leave no data behind.
func testTx(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

func createAccount(t *testing.T, tx pgx.Tx, allowNegative bool) int64 {
	t.Helper()
	var id int64
	err := tx.QueryRow(context.Background(),
		`INSERT INTO accounts (currency, allow_negative) VALUES ('USD', $1) RETURNING id`,
		allowNegative,
	).Scan(&id)
	if err != nil {
		t.Fatalf("create account: %v", err)
	}
	return id
}

// seedPosting creates two accounts, a transfer, and its two postings. Returns one posting id.
func seedPosting(t *testing.T, tx pgx.Tx) int64 {
	t.Helper()
	ctx := context.Background()
	from := createAccount(t, tx, true)
	to := createAccount(t, tx, false)

	var transferID int64
	err := tx.QueryRow(ctx,
		`INSERT INTO transfers (from_account_id, to_account_id, amount, currency)
		 VALUES ($1, $2, 1000, 'USD') RETURNING id`, from, to,
	).Scan(&transferID)
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}

	var postingID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO postings (transfer_id, account_id, amount)
		 VALUES ($1, $2, -1000), ($1, $3, 1000) RETURNING id`, transferID, from, to,
	).Scan(&postingID)
	if err != nil {
		t.Fatalf("create postings: %v", err)
	}
	return postingID
}

// asPgError extracts the Postgres error, failing the test if err is something else.
func asPgError(t *testing.T, err error) *pgconn.PgError {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		t.Fatalf("expected a Postgres error, got %T: %v", err, err)
	}
	return pe
}

// ---------- tests ----------

func TestUserAccountCannotGoNegative(t *testing.T) {
	tx := testTx(t, testPool(t))
	id := createAccount(t, tx, false)

	_, err := tx.Exec(context.Background(), `UPDATE accounts SET balance = -1 WHERE id = $1`, id)

	if pe := asPgError(t, err); pe.ConstraintName != "balance_non_negative" {
		t.Errorf("constraint = %q, want balance_non_negative", pe.ConstraintName)
	}
}

func TestSystemAccountCanGoNegative(t *testing.T) {
	tx := testTx(t, testPool(t))
	id := createAccount(t, tx, true)

	_, err := tx.Exec(context.Background(), `UPDATE accounts SET balance = -500 WHERE id = $1`, id)
	if err != nil {
		t.Fatalf("system account should allow negative balance, got %v", err)
	}
}

func TestPostingsAreAppendOnly(t *testing.T) {
	pool := testPool(t)

	tests := []struct {
		name  string
		query string
	}{
		{"update is rejected", `UPDATE postings SET amount = 999 WHERE id = $1`},
		{"delete is rejected", `DELETE FROM postings WHERE id = $1`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tx := testTx(t, pool)
			id := seedPosting(t, tx)

			_, err := tx.Exec(context.Background(), tc.query, id)

			// P0001 = raise_exception, thrown by our append-only trigger
			if pe := asPgError(t, err); pe.Code != "P0001" {
				t.Errorf("code = %s, want P0001 (message: %s)", pe.Code, pe.Message)
			}
		})
	}
}

func TestTransferConstraints(t *testing.T) {
	pool := testPool(t)

	tests := []struct {
		name           string
		amount         int64
		sameAccount    bool
		status         string
		wantConstraint string
	}{
		{"zero amount", 0, false, "pending", "amount_positive"},
		{"negative amount", -100, false, "pending", "amount_positive"},
		{"self transfer", 100, true, "pending", "distinct_accounts"},
		{"unknown status", 100, false, "teleported", "valid_status"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tx := testTx(t, pool)
			from := createAccount(t, tx, false)
			to := createAccount(t, tx, false)
			if tc.sameAccount {
				to = from
			}

			_, err := tx.Exec(context.Background(),
				`INSERT INTO transfers (from_account_id, to_account_id, amount, currency, status)
				 VALUES ($1, $2, $3, 'USD', $4)`, from, to, tc.amount, tc.status)

			if pe := asPgError(t, err); pe.ConstraintName != tc.wantConstraint {
				t.Errorf("constraint = %q, want %q", pe.ConstraintName, tc.wantConstraint)
			}
		})
	}
}
