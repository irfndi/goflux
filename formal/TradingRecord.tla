---- MODULE TradingRecord ----
(* Model of TradingRecord.Operate (pkg/trading/tradingrecord.go) and the
   Position status predicates it dispatches on (pkg/trading/position.go).
   Checked with Everystate:  npx -y everystate@0.4.11 TradingRecord.tla

   Go mapping:
   - Position.IsNew()  == entryOrder == nil && exitOrder == nil
     Position.IsOpen() == entryOrder != nil && exitOrder == nil
     Position.IsClosed()== entryOrder != nil && exitOrder != nil
   - TradingRecord.Operate: if current IsOpen, an order stamped strictly
     before the entrance time is rejected (no-op); otherwise the position
     is exited, archived to Trades, and replaced by a fresh Position.
     If current IsNew, an order stamped strictly before the last trade's
     exit time is rejected; otherwise it becomes the entrance order.
     Equal timestamps are accepted in both branches (time.Before is strict).
   - A nil TradingRecord is a no-op in Go; there is no nil state to model.

   Abstraction: the full Trades slice is replaced by the last archived
   trade's (entryT, exitT). This is future-equivalent for Operate, whose
   behaviour depends on Trades only through LastTrade().ExitOrder().
   ExecutionTime (tradingrecord.go:60). Invariants below are stated for
   this abstraction; by induction they imply the full-history versions
   (every archived trade has entry <= exit, and archived intervals do
   not overlap: exit_i <= entry_{i+1}).
   Times are small integers 0..MaxTime; (0 - 1) is the "no order" sentinel.
   "closed" is included in cur's type (it is a Position status) but the
   model must prove it unreachable as *current* under Operate: the exit
   branch archives and replaces the position atomically, so a closed
   position is never observable as current between Operate calls.
   The raw Position.Enter/Exit setters are unconditional (position.go
   Enter/Exit) and are deliberately NOT this model; see the negative
   control in PositionUnguarded.tla. *)
EXTENDS Naturals, TLC

CONSTANT MaxTime

VARIABLES cur, entryT, lastEntryT, lastExitT, hasLast
vars == <<cur, entryT, lastEntryT, lastExitT, hasLast>>

Init == /\ cur = "new"
        /\ entryT = (0 - 1)
        /\ lastEntryT = (0 - 1)
        /\ lastExitT = (0 - 1)
        /\ hasLast = FALSE

(* Operate from IsNew with a fresh order: order becomes entrance order. *)
EnterWith(t) == /\ cur = "new"
                /\ (~hasLast \/ t >= lastExitT)
                /\ cur' = "open"
                /\ entryT' = t
                /\ UNCHANGED <<lastEntryT, lastExitT, hasLast>>

(* Operate from IsOpen with a fresh order: exit, archive, fresh position. *)
ExitWith(t) == /\ cur = "open"
               /\ t >= entryT
               /\ cur' = "new"
               /\ entryT' = (0 - 1)
               /\ lastEntryT' = entryT
               /\ lastExitT' = t
               /\ hasLast' = TRUE

(* Stale order: Go returns early, state unchanged (tradingrecord.go
   lines 51-53 and 60-62). *)
RejectWith(t) == /\ \/ (cur = "open" /\ t < entryT)
                      \/ (cur = "new" /\ hasLast /\ t < lastExitT)
                 /\ UNCHANGED vars

Next == \E t \in 0..MaxTime:
          EnterWith(t) \/ ExitWith(t) \/ RejectWith(t)

EnterFresh == \E t \in 0..MaxTime: EnterWith(t)
ExitFresh  == \E t \in 0..MaxTime: ExitWith(t)

(* Fairness is an assumption about the *caller*, not a property of
   TradingRecord: the environment eventually submits a non-stale order.
   A fresh order always exists (t = MaxTime >= any recorded time), so
   EnterFresh is enabled exactly when cur = "new" and ExitFresh exactly
   when cur = "open". *)
Spec == Init /\ [][Next]_vars /\ SF_vars(EnterFresh) /\ SF_vars(ExitFresh)

TypeOK == /\ cur \in {"new", "open", "closed"}
          /\ entryT \in (0 - 1)..MaxTime
          /\ lastEntryT \in (0 - 1)..MaxTime
          /\ lastExitT \in (0 - 1)..MaxTime
          /\ hasLast \in BOOLEAN

CurNeverClosed == cur /= "closed"

NewHasNoEntry == cur = "new" => entryT = (0 - 1)

OpenHasEntry == cur = "open" => entryT /= (0 - 1)

LastTradeWellFormed ==
  hasLast => (lastEntryT /= (0 - 1) /\ lastExitT /= (0 - 1) /\ lastEntryT <= lastExitT)

NoLastTradeSentinels == ~hasLast => (lastEntryT = (0 - 1) /\ lastExitT = (0 - 1))

(* Never re-enter at a time before the previous exit. *)
CurrentEntryNotBeforeLastExit ==
  (cur = "open" /\ hasLast) => lastExitT <= entryT

(* Action properties: hold on every non-stuttering step. *)
NoDoubleEnter ==
  [][(cur = "open" /\ cur' = "open") => entryT' = entryT]_vars

NoExitFromNew ==
  [][cur = "new" => (lastEntryT' = lastEntryT
                      /\ lastExitT' = lastExitT
                      /\ hasLast' = hasLast)]_vars

(* Liveness, under the caller-fairness assumption in Spec. *)
EntryEventually == [](cur = "new" ~> cur = "open")
ExitEventually  == [](cur = "open" ~> cur = "new")

====
