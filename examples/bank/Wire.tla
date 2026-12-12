------------------------------ MODULE Wire ------------------------------
\* Two concurrent transfers over a set of accounts, as in README's transfer().
\* Each transfer checks the balance, withdraws, then deposits. Atomic = FALSE leaves a gap
\* between the check and the withdrawal, which is where the overdraft gets in.
EXTENDS Integers

CONSTANTS People,     \* {"alice", "bob"}
          Transfers,  \* {1, 2}: the concurrent transfers
          MaxAmount,  \* largest single transfer
          Limit,      \* starting balances are 1..Limit
          Atomic      \* TRUE = check and withdraw happen in one step

VARIABLES acct,       \* acct[p]: that person's balance
          pc,         \* pc[t]: where transfer t has got to
          amnt, from, to

vars == <<acct, pc, amnt, from, to>>

\* Every starting balance, amount and pair of people at once: TLC checks all of them.
Init == /\ acct \in [People -> 1..Limit]
        /\ pc = [t \in Transfers |-> "check"]
        /\ amnt \in [Transfers -> 1..MaxAmount]
        /\ from \in [Transfers -> People]
        /\ to \in [Transfers -> People]

\* The balance check. With Atomic = FALSE nothing stops the other transfer running before Withdraw.
Check(t) == /\ pc[t] = "check"
            /\ IF acct[from[t]] >= amnt[t]
                 THEN /\ pc' = [pc EXCEPT ![t] = IF Atomic THEN "deposit" ELSE "withdraw"]
                      /\ acct' = IF Atomic THEN [acct EXCEPT ![from[t]] = @ - amnt[t]] ELSE acct
                 ELSE /\ pc' = [pc EXCEPT ![t] = "done"]
                      /\ UNCHANGED acct
            /\ UNCHANGED <<amnt, from, to>>

Withdraw(t) == /\ pc[t] = "withdraw"
               /\ acct' = [acct EXCEPT ![from[t]] = @ - amnt[t]]
               /\ pc' = [pc EXCEPT ![t] = "deposit"]
               /\ UNCHANGED <<amnt, from, to>>

Deposit(t) == /\ pc[t] = "deposit"
              /\ acct' = [acct EXCEPT ![to[t]] = @ + amnt[t]]
              /\ pc' = [pc EXCEPT ![t] = "done"]
              /\ UNCHANGED <<amnt, from, to>>

\* Any transfer may take its next step at any time: that is what "concurrent" means here.
Next == \E t \in Transfers : Check(t) \/ Withdraw(t) \/ Deposit(t)
Spec == Init /\ [][Next]_vars

NoOverdrafts == \A p \in People : acct[p] >= 0
=========================================================================
