package wallet_test

import (
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/madhuroshan/payments/internal/platform/postgres"
	"github.com/madhuroshan/payments/internal/wallet"
)

// newStore connects to the database in WALLET_TEST_DATABASE_URL. Without it the test is skipped
// and go test ./... still passes on a machine without docker.
func newStore(t *testing.T) *wallet.Store {
	t.Helper()
	dsn := os.Getenv("WALLET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("WALLET_TEST_DATABASE_URL is not set, skipping test")
	}

	pool, err := postgres.NewPool(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}

	t.Cleanup(pool.Close)
	return wallet.NewStore(pool)
}

// newAccount opens a fresh USD account, so every account works on its own data.
func newAccount(t *testing.T, s *wallet.Store, name string, side wallet.Direction) uuid.UUID {
	t.Helper()
	acc, err := s.CreateAccount(t.Context(), wallet.NewAccount{
		Name:          name,
		Currency:      "USD",
		NormalBalance: side,
	})

	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	return acc.ID
}

// balance returns an accounts current balance in cents.
func balance(t *testing.T, s *wallet.Store, id uuid.UUID) int64 {
	t.Helper()
	b, err := s.Balance(t.Context(), id)
	if err != nil {
		t.Fatal("balance: %w", err)
	}
	return b.Balance
}

// ----------------------- TESTS ----------------------------
func TestPostTransaction(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	bank := newAccount(t, s, "bank", wallet.Debit)
	alice := newAccount(t, s, "alice", wallet.Credit)

	tx, err := s.PostTransaction(t.Context(), wallet.NewTransaction{
		Description: "Alice deposits $50",
		Postings: []wallet.Posting{
			{AccountID: bank, Direction: wallet.Debit, Amount: 5000, Currency: "USD"},
			{AccountID: alice, Direction: wallet.Credit, Amount: 5000, Currency: "USD"},
		},
	})

	if err != nil {
		t.Fatalf("post transaction: %v", err)
	}

	if got := balance(t, s, bank); got != 5000 {
		t.Errorf("bank balance = %d, want = 5000", got)
	}

	if got := balance(t, s, alice); got != 5000 {
		t.Errorf("alice balance = %d, want = 5000", got)
	}

	entries, err := s.Entries(t.Context(), alice, 0, 10)
	if err != nil {
		t.Fatalf("entries,: %v", err)
	}
	if len(entries) != 1 || entries[0].TransactionID != tx.ID {
		t.Errorf("alice has %d entries, want 1 in transaction %s", len(entries), tx.ID)
	}
}

func TestPostTransactionRejectsUnbalanced(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	alice := newAccount(t, s, "alice", wallet.Credit)
	bob := newAccount(t, s, "bob", wallet.Credit)

	// Alice pays 20$ but Bob receives 15$, 5$ vanishes.
	_, err := s.PostTransaction(t.Context(), wallet.NewTransaction{
		Description: "Alice pays bob $20",
		Postings: []wallet.Posting{
			{AccountID: alice, Direction: wallet.Debit, Amount: 2000, Currency: "USD"},
			{AccountID: bob, Direction: wallet.Credit, Amount: 1500, Currency: "USD"},
		},
	})

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("got error %v, want a check_violation (23514) from Postgres", err)
	}

	t.Logf("rejected by Postgres: %s", pgErr.Message)

	// Atomic: the entries inserted before the failed commit were rolled back too.
	if got := balance(t, s, bob); got != 0 {
		t.Errorf("bob balance = %d, want = 0", got)
	}

	if got := balance(t, s, alice); got != 0 {
		t.Errorf("alice balance = %d, want = 0", got)
	}

}

func TestAccountNotFound(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	_, err := s.Account(t.Context(), uuid.New())

	if !errors.Is(err, wallet.ErrAccountNotFound) {
		t.Fatalf("got error = %v, want ErrorAccountNotFound", err)
	}
}
