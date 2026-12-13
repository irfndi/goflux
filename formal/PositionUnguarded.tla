---- MODULE PositionUnguarded ----
(* NEGATIVE CONTROL -- expected to FAIL. Do not "fix" this spec.
   Models the raw exported setters Position.Enter / Position.Exit
   (pkg/trading/position.go:36-42), which assign unconditionally:
     func (p *Position) Enter(order Order) { p.entryOrder = &order }
     func (p *Position) Exit(order Order)  { p.exitOrder = &order }
   Unlike TradingRecord.Operate, nothing here checks the current
   status or the order timestamp. Consequences the checker must find:
   - Exit on a new position creates entry = none, exit = some: NONE of
     IsNew/IsOpen/IsClosed holds (StatusExhaustive violated).
   - Enter on an open position overwrites its entrance order
     (NoOverwriteWhileOpen violated).
   TradingRecord.tla is the guarded counterpart: Operate dispatches on
   status and rejects stale orders, so neither failure is reachable
   through it. This file exists to prove the properties in
   TradingRecord.tla are not vacuous (the checker can fail) and to pin
   the hazard for direct Position users. Run: everystate
   PositionUnguarded.tla  -> exit 12, invariant StatusExhaustive. *)
EXTENDS Naturals

CONSTANT MaxTime

VARIABLES entryT, exitT
vars == <<entryT, exitT>>

Init == /\ entryT = (0 - 1)
        /\ exitT = (0 - 1)

EnterRaw(t) == /\ entryT' = t
               /\ exitT' = exitT

ExitRaw(t) == /\ exitT' = t
              /\ entryT' = entryT

Next == \E t \in 0..MaxTime: EnterRaw(t) \/ ExitRaw(t)

Spec == Init /\ [][Next]_vars

IsNew    == entryT = (0 - 1) /\ exitT = (0 - 1)
IsOpen   == entryT /= (0 - 1) /\ exitT = (0 - 1)
IsClosed == entryT /= (0 - 1) /\ exitT /= (0 - 1)

StatusExhaustive == IsNew \/ IsOpen \/ IsClosed

NoOverwriteWhileOpen ==
  [][((entryT /= (0 - 1) /\ exitT = (0 - 1)
        /\ entryT' /= (0 - 1) /\ exitT' = (0 - 1)))
       => entryT' = entryT]_vars

====
