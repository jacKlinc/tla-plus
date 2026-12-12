# Learning TLA+

A TLA+ sandbox with no Toolbox: specs are plain text, and `tlacheck` runs TLC over them from the terminal.

## Running it

```sh
go run ./cmd/tlacheck        # check every config
go run ./cmd/tlacheck -v     # and print TLC's full output
```

The first run downloads `tla2tools.jar` into `.tlc-cache/` and checks its SHA-256; later runs reuse it.
Everything it needs is in [`tlc.yaml`](tlc.yaml): the pinned TLC version, where the specs live, and TLC's flags.

Each `<Module>.cfg` under `examples/` is checked against `<Module>.tla` beside it:

- `<Module>.cfg` **must pass**.
- `<Module>.<name>.fails.cfg` **must find a violation**. It pins the counterexample a fix answers, so a
  spec can't quietly drift into passing for the wrong reason.

Same convention, same pinned jar and same exit codes as the `tla-check` CI component in agentkit, so a spec
written here can move straight into a repo's `tla/` directory.

## Reading a counterexample

`examples/bank/Wire.tla` models the race below. One constant, `Atomic`, decides whether the balance check and
the withdrawal happen in a single step. `Wire.cfg` sets it `TRUE` and passes. `Wire.race.fails.cfg` sets it
`FALSE`, and TLC prints the shortest behaviour that breaks `NoOverdrafts`:

```
State 1   acct = [alice |-> 1, bob |-> 1]   pc = <<"check", "check">>
State 2   acct = [alice |-> 1, bob |-> 1]   pc = <<"withdraw", "check">>
State 3   acct = [alice |-> 1, bob |-> 1]   pc = <<"withdraw", "withdraw">>
State 4   acct = [alice |-> 1, bob |-> 0]   pc = <<"withdraw", "deposit">>
State 5   acct = [alice |-> 1, bob |-> -1]  pc = <<"deposit", "deposit">>
```

Bob has 1. Both transfers check his balance (states 2 and 3) and both see enough, because neither has taken the
money yet. Then both withdraw, and bob ends at −1. The whole bug is the gap between state 2 and state 3 — a gap
no test would think to open. TLC found it across ~33,000 states in under a second.

`pc` is the program counter: where each of the two transfers has got to. It is the one piece of bookkeeping the
model needs that the Python sketch below leaves implicit, and it is what makes the interleaving visible.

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
