# Double-Entry Ledger

Desiging a postgres schema to build a double entry ledger with strict rules so bad data isnt here.
 
 1. Double entry book keeping
 2. One data base per service - a postgres init script 
 3. golang-migrate = versioned and reversible schema changes 
 

### Double-entry bookkeeping:

Every movement of money is recorded twice - where it comes from, where it goes to
Money never simply vanishes or created, it always moves, all we need is to track the movements
