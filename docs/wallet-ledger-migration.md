# Wallet ledger migration

This document explains the initial wallet schema in
[`000001_init_ledger.up.sql`](../db/wallet/migrations/000001_init_ledger.up.sql)
and its rollback in
[`000001_init_ledger.down.sql`](../db/wallet/migrations/000001_init_ledger.down.sql).
The migration creates a small double-entry ledger: transactions group ledger
entries, and account balances are calculated from those entries.

## Schema and behavior

### Migration transaction

The outer `BEGIN` and `COMMIT` make the schema setup one PostgreSQL transaction.
If a statement fails before `COMMIT`, PostgreSQL rolls back the DDL from this
file. The `migrate` tool separately records the migration version and whether
execution is dirty; changing a migration file does not update that record.

### `entry_direction`

```sql
CREATE TYPE entry_direction AS ENUM ('debit', 'credit');
```

This enum restricts ledger entries and account normal-balance settings to the
two supported directions.

### `accounts`

Each row represents a wallet or a system account:

- `id` is a generated UUID primary key.
- `owner_id` is nullable so system accounts can have no user owner.
- `name` must not be empty.
- `currency` must be three uppercase letters.
- `normal_balance` determines which entry direction increases the displayed
  account balance.
- `created_at` defaults to the time the row is inserted.
- `UNIQUE (id, currency)` supports the composite foreign key from `entries`.
  The UUID is already unique, but PostgreSQL requires the referenced column
  pair to be unique for that foreign key.

`accounts_owner_id_idx` indexes owner lookups.

### `transactions`

This table is the journal header: one row describes a movement of money and
groups its ledger entries. It has a generated UUID, a required description,
and an insertion timestamp. The comment about an idempotency key is a TODO;
this migration does not add one.

### `entries`

Each entry is one debit or credit line:

- `id` is an identity-generated `bigint` primary key.
- `transaction_id` references the transaction being recorded.
- `(account_id, currency)` references an account with the same currency.
- `direction` is a debit or credit.
- `amount` must be a positive integer.
- `created_at` defaults to the insertion time.

The transaction and account foreign-key columns are indexed explicitly because
PostgreSQL does not automatically create indexes on the referencing side of a
foreign key.

### Deferred transaction-balance check

`check_transaction_balanced()` is called by two `DEFERRABLE INITIALLY DEFERRED`
constraint triggers:

- `transaction_balanced` runs after a transaction is inserted.
- `entries_balanced` runs after an entry is inserted.

The checks are deferred until commit so the application can insert a
transaction and all its entries before validation. For the affected
transaction, the function:

1. Finds its ID from `NEW.id` for a `transactions` insert, or
   `NEW.transaction_id` for an `entries` insert.
2. Rejects a transaction with no entries.
3. Groups entries by currency and rejects any group whose debits and credits
   do not sum to zero. Debits contribute a positive amount and credits a
   negative amount to this check.

The check is per currency, so entries in different currencies cannot offset
each other.

### Append-only triggers

`forbid_ledger_update()` raises an exception with SQLSTATE
`restrict_violation`. The `transactions_append_only` and
`entries_append_only` triggers call it before row-level `UPDATE` or `DELETE`
operations. The intended correction for a posted movement is a reversing
transaction rather than editing its history.

These triggers cover row updates and deletes; they do not add a `TRUNCATE`
trigger or replace database permission controls.

### `account_balances` view

The view derives each account's balance from its entries instead of storing a
mutable balance:

- An entry matching the account's `normal_balance` adds to the balance.
- An entry in the opposite direction subtracts from it.
- Accounts without entries show a balance of zero.

The result is grouped by account and includes its ID, name, currency, and
calculated balance.

## Rollback

The down migration removes the view first, then the dependent tables, then the
trigger functions and enum type. It also wraps those drops in a transaction.
Running it removes the ledger schema and its data, so use it only when that is
intended.

## What was fixed

The initial migration attempts exposed several issues:

- The `accounts` and `transactions` table definitions were missing terminating
  semicolons. The `entries` definition also needed a comma between its
  `created_at` column and its table-level foreign key.
- In PL/pgSQL, `USING ERRCODE` is part of the `RAISE` statement. A semicolon
  before `USING` ended the statement too early and caused a syntax error.
- The deferred entries trigger runs after `INSERT`, so its row is `NEW`.
  Reading `OLD.transaction_id` there would not identify the inserted entry's
  transaction. The function now uses `NEW.transaction_id`.
- A failed migration leaves a dirty version in the migration metadata. Editing
  the SQL does not clear that state. Also, version `0` is not a migration in
  this directory: its only migration is version `1`.

The SQL file wraps its DDL in `BEGIN` and `COMMIT`, so a SQL error should roll
back the schema changes from that run. Before resetting migration metadata,
check that no schema objects were created or changed outside that transaction.

For this CLI, pass `--` before the negative version so it is parsed as the
`force` command's argument rather than as an option:

```sh
migrate -path db/wallet/migrations \
  -database "postgres://payments:payments@localhost:5432/wallet?sslmode=disable" \
  force -- -1

migrate -path db/wallet/migrations \
  -database "postgres://payments:payments@localhost:5432/wallet?sslmode=disable" \
  up
```

`-1` represents the state before the first migration. Do not use `force 0` here:
there is no version-0 migration file, so a subsequent `up` cannot resolve that
version from the migration source.
