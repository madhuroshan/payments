\set VERBOSITY terse

INSERT INTO accounts (name, currency, normal_balance) 
VALUES ('bank', 'USD', 'debit') RETURNING id as bank \gset
INSERT INTO accounts (name, currency, normal_balance)
VALUES ('alice', 'USD', 'credit') RETURNING id as alice \gset
INSERT INTO accounts (name, currency, normal_balance)
VALUES ('bob', 'USD', 'credit') RETURNING id as bob \gset

BEGIN;
INSERT INTO transactions (description) 
VALUES ('Alice deposits $100') RETURNING id as tx1 \gset
INSERT INTO entries (transaction_id, account_id, direction, amount, currency) VALUES
(:'tx1', :'bank', 'debit', 10000, 'USD'),
(:'tx1', :'alice', 'credit', 10000, 'USD');
COMMIT;

BEGIN;
INSERT INTO transactions (description)
VALUES ('Alice pays Bob $25') RETURNING id as tx2 \gset
INSERT INTO entries (transaction_id, account_id, direction, amount, currency) VALUES
(:'tx2', :'alice', 'debit', 2500, 'USD'),
(:'tx2', :'bob', 'credit', 1500, 'USD');
COMMIT;


SELECT name, balance
FROM account_balances
WHERE account_id IN (:'bank', :'alice', :'bob')
ORDER BY name;

