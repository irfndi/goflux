---- MODULE RuleStrategy ----
(* Model of RuleStrategy.ShouldEnter / ShouldExit
   (pkg/trading/strategy.go lines 35-59), checked with Everystate:
   npx -y everystate@0.4.11 RuleStrategy.tla
   (second config: npx -y everystate@0.4.11 -config RuleStrategyNeg.cfg RuleStrategy.tla)

   Go mapping (evaluation order in Go is nil-checks first, then the
   index/position gate, then the rule; conjunction is commutative so
   the model writes one conjunction):
   - EntryRule nil or record nil  => ShouldEnter = FALSE (strategy.go:37)
   - index > UnstablePeriod (strict) and CurrentPosition().IsNew(),
     then EntryRule.IsSatisfied(index, record)        (strategy.go:41)
   - symmetric for ShouldExit with IsOpen             (strategy.go:49-55)
   NewRuleStrategy rejects nil rules at construction (strategy.go:24-27)
   but a struct literal bypasses it, which is why ShouldEnter rechecks.

   The predicates are pure functions of one snapshot (index, position
   status, rule outcomes, nil-ness). The environment therefore steps
   through *arbitrary* snapshots; position transitions are unconstrained
   (the snapshot may have been produced by TradingRecord.Operate, by
   hand, or not at all). Invariants then hold for every snapshot, which
   is stronger than holding only for Operate-reachable ones.
   "closed" is included for totality: a closed current position makes
   both predicates false. (Under Operate alone a closed current is
   unreachable; see TradingRecord.tla CurNeverClosed.) *)
EXTENDS Naturals

CONSTANTS UnstablePeriod, MaxIdx

VARIABLES idx, pos, entrySat, exitSat, hasEntryRule, hasExitRule, hasRecord
vars == <<idx, pos, entrySat, exitSat, hasEntryRule, hasExitRule, hasRecord>>

TypeOK == /\ idx \in 0..MaxIdx
          /\ pos \in {"new", "open", "closed"}
          /\ entrySat \in BOOLEAN
          /\ exitSat \in BOOLEAN
          /\ hasEntryRule \in BOOLEAN
          /\ hasExitRule \in BOOLEAN
          /\ hasRecord \in BOOLEAN

Init == TypeOK

EnvStep == /\ idx' \in 0..MaxIdx
           /\ pos' \in {"new", "open", "closed"}
           /\ entrySat' \in BOOLEAN
           /\ exitSat' \in BOOLEAN
           /\ hasEntryRule' \in BOOLEAN
           /\ hasExitRule' \in BOOLEAN
           /\ hasRecord' \in BOOLEAN

Next == EnvStep

Spec == Init /\ [][Next]_vars

ShouldEnter == hasEntryRule /\ hasRecord /\ idx > UnstablePeriod
               /\ pos = "new" /\ entrySat

ShouldExit == hasExitRule /\ hasRecord /\ idx > UnstablePeriod
              /\ pos = "open" /\ exitSat

EnterOnlyWhenStable == ShouldEnter => idx > UnstablePeriod

EnterOnlyWhenNew == ShouldEnter => pos = "new"

EnterOnlyWhenSatisfied ==
  ShouldEnter => (entrySat /\ hasEntryRule /\ hasRecord)

ExitOnlyWhenStable == ShouldExit => idx > UnstablePeriod

ExitOnlyWhenOpen == ShouldExit => pos = "open"

ExitOnlyWhenSatisfied ==
  ShouldExit => (exitSat /\ hasExitRule /\ hasRecord)

NeverEnterAndExit == ~(ShouldEnter /\ ShouldExit)

(* The boundary itself is quiet: index = UnstablePeriod never fires.
   This pins the strict inequality in strategy.go:41,55. *)
AtUnstableBoundaryQuiet ==
  idx = UnstablePeriod => ~(ShouldEnter \/ ShouldExit)

====
