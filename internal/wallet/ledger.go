package wallet

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/madhuroshan/payments/internal/wallet/walletdb"
)

// Ledger represents the wallet's ledger, which tracks all financial transactions.
// Posting is one line of a transaction,: money in to or out of an account.
type Posting struct {
	AccountID uuid.UUID
	Direction Direction
	Amount    int64
	Currency  string
}

// NewTransaction represents a financial transaction in the wallet, which consists of multiple postings.
type NewTransaction struct {
	Description string
	Postings    []Posting
}

// Transaction is a posted journal entry, together with its entries.
type Transaction struct {
	walletdb.Transaction
	Entries []Entry `json:"entries"`
}

// inTx runs fn inside a database transaction.
// If fn returns an error, the transaction is rolled back. If fn returns nil, the transaction is committed.
func (s *Store) inTx(ctx context.Context, fn func(q *walletdb.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	// Rollback is a no-op once the transcation has been committed, so we can defer it here.
	defer tx.Rollback(ctx)

	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}

	// Deferred constraints, like our balance check, run here, at commit.
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// PostTransaction records a transaction and all of its entries atomically:
// either all of the entries are recorded, or none of them are. Postgres rejects the
// whole thing at commit if debits and credits don't balance, or if any account would go negative.
func (s *Store) PostTransaction(ctx context.Context, nt NewTransaction) (Transaction, error) {
	var posted Transaction
	err := s.inTx(ctx, func(q *walletdb.Queries) error {
		journal, err := q.CreateTransaction(ctx, nt.Description)
		if err != nil {
			return fmt.Errorf("insert transaction: %w", err)
		}

		posted.Transaction = journal

		for _, p := range nt.Postings {
			entry, err := q.CreateEntry(ctx, walletdb.CreateEntryParams{
				AccountID:     p.AccountID,
				TransactionID: journal.ID,
				Direction:     p.Direction,
				Amount:        p.Amount,
				Currency:      p.Currency,
			})
			if err != nil {
				return fmt.Errorf("insert entry: %w", err)
			}
			posted.Entries = append(posted.Entries, entry)
		}
		return nil
	})

	if err != nil {
		return Transaction{}, fmt.Errorf("post transaction: %w", err)
	}

	return posted, nil
}
