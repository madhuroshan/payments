// Home for wallet store related code: accounts, balances, and transactions.
package wallet

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/madhuroshan/payments/internal/wallet/walletdb"
)

// The generated models double as our domain types for now. The aliases
// mean callers ever only import package wallet and don't need to know about the walletdbv
type (
	Account        = walletdb.Account
	AccountBalance = walletdb.AccountBalance
	Entry          = walletdb.Entry
	NewAccount     = walletdb.CreateAccountParams
	Direction      = walletdb.EntryDirection
)

const (
	Debit  = walletdb.EntryDirectionDebit
	Credit = walletdb.EntryDirectionCredit
)

// ErrAccountNotFound is returned when an account is not found in the store.
var ErrAccountNotFound = errors.New("wallet: account not found")

// Store is the wallet's data access layer, often called repository. wraps the sqlc queries and database connection pool.
type Store struct {
	pool *pgxpool.Pool
	q    *walletdb.Queries
}

// NewStore creates a new Store instance with the given database connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{
		pool: pool,
		q:    walletdb.New(pool),
	}
}

// CreateAccount creates a new account in the store with the given parameters.
func (s *Store) CreateAccount(ctx context.Context, a NewAccount) (Account, error) {
	acc, err := s.q.CreateAccount(ctx, a)
	if err != nil {
		return Account{}, fmt.Errorf("wallet: create account: %w", err)
	}
	return acc, nil
}

// Account retrieves an account from the store by its ID.
func (s *Store) Account(ctx context.Context, id uuid.UUID) (Account, error) {
	acc, err := s.q.GetAccount(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("get account: %s: %w", id, err)
	}
	return acc, nil
}

// Balance returns the balance of an account by its ID.
func (s *Store) Balance(ctx context.Context, id uuid.UUID) (AccountBalance, error) {
	balance, err := s.q.GetAccountBalance(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return AccountBalance{}, ErrAccountNotFound
	}
	if err != nil {
		return AccountBalance{}, fmt.Errorf("get balance: %s: %w", id, err)
	}
	return balance, nil
}

// Entries returns the entries of an account by its ID. Pass 0 as before for the first page
// then the id of the last entry you received.
func (s *Store) Entries(ctx context.Context, id uuid.UUID, before int64, limit int32) ([]Entry, error) {
	if before <= 0 {
		before = math.MaxInt64
	}

	entries, err := s.q.ListEntriesByAccount(ctx, walletdb.ListEntriesByAccountParams{
		AccountID: id,
		BeforeID:  before,
		PageSize:  limit,
	})

	if err != nil {
		return nil, fmt.Errorf("list entries: %s: %w", id, err)
	}
	return entries, nil
}
