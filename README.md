# Learning TLA+

A TLA+ sandbox with no Toolbox: specs are plain text and TLC runs from the terminal.

## Running it

Get the jar once:

```sh
curl -fsSLo tla2tools.jar https://github.com/tlaplus/tlaplus/releases/download/v1.7.4/tla2tools.jar
```

Then:

```sh
./tlc examples/bank/Wire.tla                                          # passes
./tlc examples/bank/Wire.tla -config examples/bank/Wire.race.fails.cfg # finds the overdraft
```

## What each file does

- `tlc`: three lines wrapping `java -cp tla2tools.jar tlc2.TLC -deadlock`, so the jar path isn't retyped.
  `-deadlock` turns deadlock checking off; these models describe runs that are meant to end.
- `Wire.tla`: the spec. `CONSTANTS` are the bounds a config fills in, `VARIABLES` are what changes,
  `Init` is every allowed starting state, and `Check`/`Withdraw`/`Deposit` are one step each.
- `Wire.cfg`: values for the constants, plus `INVARIANT NoOverdrafts`. TLC uses it automatically because it
  is named after the module.
- `Wire.race.fails.cfg`: the same spec with `Atomic = FALSE`, which opens a gap between the balance check and
  the withdrawal. Both transfers check bob's balance of 1, both see enough, both withdraw, bob ends at −1.

## Race Condition Example

There is a bank that supports withdrawals and deposits. A naive implementation looks like this:
```python
def transfer(from, to, amount):
  if from.balance >= amount:
      from.balance -= amount
      to.balance += amount
```

Two places it could fail:
1. Users can start more than one transfer
2. Transfers are nonatomic meaning one can finish while another is in process

It is pretty rare to have this race condition but it can happen. TLA+ addresses these potential concurrency design flaws

## TLA+ Structure

### Spec

> Describes the system and what it can do

Design:
- Set of accounts, each has a number representing the balance
- Any account can transfer any amount
- Transfer checks for sufficient funds
- Transfer are concurrent

> Behaviours are possible execution paths that must align with a spec's properties

> Properties are the system requirements that define the bounds of the behaviour

Example property: No negative balance


### Model Checker

> Takes the spec and properties then generates every possible behaviour
and check they align with the properties

- If it fails, the checker will return the error trace detailing reproduicibilty 
- TLC is a popular model checker

### Model

> Checking every possible behaviour is not feasible. Instead, constrain the runtime parameters

Example:
- All behaviours for 3 accounts
- Up to 10 dollars per account
- Two transfers
- Up to 10 dollars per transfer

This does not eliminate errors rather guarantees for the input space


> Invariants & Idempotency: using idempotency keys can prevent repeating messages where the invariant is "a message should not be sent twice"

## How the spec is built

`Wire.tla` is raw TLA+ rather than PlusCal, so there is no translation step and nothing hidden. Four pieces:

| Piece | What it is |
| --- | --- |
| `CONSTANTS` | the model's bounds, filled in by a `.cfg`: who, how many transfers, how much money |
| `VARIABLES` | everything that changes — balances, and each transfer's program counter |
| `Init` | every allowed starting state at once; TLC checks all of them |
| `Check` / `Withdraw` / `Deposit` | one step each, and `Next` says any transfer may take its next step at any time |

`NoOverdrafts` is the invariant: TLC asserts it after every single step, in every interleaving.
