---- MODULE TelemetryReporter ----
(* Model of the telemetry Reporter lifecycle
   (pkg/telemetry/telemetry.go), checked with Everystate:
   npx -y everystate@0.4.11 TelemetryReporter.tla

   Go mapping:
   - Enable(endpoint,token) closes any existing reporter, installs a new
     enabled Reporter (buffered channel cap 100, batchSize 10,
     flushInterval 30s) and starts flushLoop.        (telemetry.go:63-84)
   - Disable() closes the reporter and sets defaultReporter = nil.
     (telemetry.go:94-101)
   - ReportUsage/ReportError copy the reporter pointer under mu.RLock,
     check enabled, build a payload, then call send(). (lines 105-160)
   - send(): under sendMu.RLock, if closed drop; else non-blocking
     enqueue, dropping silently when the buffer is full. (162-176)
   - flushLoop: receives into batch, flushes (post per item, errors
     swallowed) when batch reaches batchSize, on ticker, or on
     closeCh; on closeCh it flushes the current batch and returns.
     (178-222)
   - Close(): sync.Once; under sendMu.Lock sets closed = true, closes
     closeCh, unlocks, waits for flushLoop.          (247-258)

   Model encoding:
   - phase "off"     defaultReporter == nil
     phase "live"    installed, closed == false, flushLoop running
     phase "closing" closed == true set, flushLoop not yet exited
     phase "closed"  flushLoop exited, reporter still installed
   - The linearization point of a Report is send()'s closed check under
     sendMu (Close takes the write lock to set closed), so Report* are
     atomic here; the window where a caller has copied the pointer but
     not yet sent is covered by ReportDroppedClosed from "closing".
   - Dequeue/TickFlush/CloseFlushExit are the flushLoop goroutine's
     select cases. Go's select picks randomly among ready cases, so
     Dequeue stays enabled in "closing": items may still move
     buffer -> batch before the closeCh case is picked. Items still in
     the channel buffer when closeCh is picked are stranded (counted,
     not flushed): the buffer channel is never closed and the close
     case flushes only the accumulated batch. See FORMAL.md finding F4.
   - "flushed" counts items handed to post() (batch cleared by a
     flush). Go swallows post errors, so flushed does NOT mean the
     HTTP POST succeeded; delivery is outside this model.
   - Timing is abstracted: TickFlush is the 30s ticker as a
     nondeterministic action. BatchSize/Cap/MaxAttempts are cfg
     constants (Go: 10, 100; attempts bounded only to keep the model
     finite). Enable from "live"/"closing" in Go first Close()s the old
     reporter (blocking), i.e. the CloseStart/CloseFlushExit/Enable
     composition modelled here; Enable/Disable hold mu.Lock across
     that Close, so concurrent Report* callers block on mu.RLock in
     Go and then observe the new/nil reporter -- the atomic Report*
     actions here cover the interleavings that survive that lock. *)
EXTENDS Naturals, TLC

CONSTANTS Cap, BatchSize, MaxAttempts

VARIABLES phase, buf, batch, flushed, stranded,
          droppedOff, droppedFull, droppedClosed, attempts
vars == <<phase, buf, batch, flushed, stranded,
          droppedOff, droppedFull, droppedClosed, attempts>>

Init == /\ phase = "off"
        /\ buf = 0
        /\ batch = 0
        /\ flushed = 0
        /\ stranded = 0
        /\ droppedOff = 0
        /\ droppedFull = 0
        /\ droppedClosed = 0
        /\ attempts = 0

(* ReportUsage/ReportError with no reporter installed: early return. *)
ReportOff == /\ phase = "off"
             /\ attempts < MaxAttempts
             /\ attempts' = attempts + 1
             /\ droppedOff' = droppedOff + 1
             /\ UNCHANGED <<phase, buf, batch, flushed, stranded,
                            droppedFull, droppedClosed>>

(* send() enqueue succeeds. *)
ReportBuffered == /\ phase = "live"
                  /\ buf < Cap
                  /\ attempts < MaxAttempts
                  /\ buf' = buf + 1
                  /\ attempts' = attempts + 1
                  /\ UNCHANGED <<phase, batch, flushed, stranded,
                                 droppedOff, droppedFull, droppedClosed>>

(* send() default case: buffer full, drop silently. *)
ReportDroppedFull == /\ phase = "live"
                     /\ buf = Cap
                     /\ attempts < MaxAttempts
                     /\ droppedFull' = droppedFull + 1
                     /\ attempts' = attempts + 1
                     /\ UNCHANGED <<phase, buf, batch, flushed, stranded,
                                    droppedOff, droppedClosed>>

(* send() observes closed (pointer copied before Close). *)
ReportDroppedClosed == /\ phase \in {"closing", "closed"}
                       /\ attempts < MaxAttempts
                       /\ droppedClosed' = droppedClosed + 1
                       /\ attempts' = attempts + 1
                       /\ UNCHANGED <<phase, buf, batch, flushed, stranded,
                                      droppedOff, droppedFull>>

(* flushLoop buffer case, with the synchronous batchSize flush. *)
Dequeue == /\ phase \in {"live", "closing"}
           /\ buf > 0
           /\ buf' = buf - 1
           /\ IF batch + 1 = BatchSize
              THEN batch' = 0
              ELSE batch' = batch + 1
           /\ IF batch + 1 = BatchSize
              THEN flushed' = flushed + BatchSize
              ELSE flushed' = flushed
           /\ UNCHANGED <<phase, stranded, droppedOff, droppedFull,
                          droppedClosed, attempts>>

(* flushLoop ticker case. *)
TickFlush == /\ phase \in {"live", "closing"}
             /\ batch > 0
             /\ flushed' = flushed + batch
             /\ batch' = 0
             /\ UNCHANGED <<phase, buf, stranded, droppedOff, droppedFull,
                            droppedClosed, attempts>>

(* Close(): closed := true under sendMu.Lock, close(closeCh). *)
CloseStart == /\ phase = "live"
              /\ phase' = "closing"
              /\ UNCHANGED <<buf, batch, flushed, stranded, droppedOff,
                             droppedFull, droppedClosed, attempts>>

(* flushLoop closeCh case: flush batch, return. Buffered items that
   were never received into batch are stranded. *)
CloseFlushExit == /\ phase = "closing"
                  /\ flushed' = flushed + batch
                  /\ stranded' = stranded + buf
                  /\ batch' = 0
                  /\ buf' = 0
                  /\ phase' = "closed"
                  /\ UNCHANGED <<droppedOff, droppedFull, droppedClosed,
                                 attempts>>

(* Disable() after Close(): defaultReporter = nil. *)
Disable == /\ phase = "closed"
           /\ phase' = "off"
           /\ UNCHANGED <<buf, batch, flushed, stranded, droppedOff,
                          droppedFull, droppedClosed, attempts>>

(* Enable() installs a fresh reporter (old one already closed). *)
Enable == /\ phase \in {"off", "closed"}
          /\ phase' = "live"
          /\ UNCHANGED <<buf, batch, flushed, stranded, droppedOff,
                         droppedFull, droppedClosed, attempts>>

Next == ReportOff \/ ReportBuffered \/ ReportDroppedFull
        \/ ReportDroppedClosed \/ Dequeue \/ TickFlush \/ CloseStart
        \/ CloseFlushExit \/ Disable \/ Enable

Spec == Init /\ [][Next]_vars /\ WF_vars(TickFlush)
          /\ WF_vars(CloseFlushExit)

TypeOK == /\ phase \in {"off", "live", "closing", "closed"}
          /\ buf \in 0..Cap
          /\ batch \in 0..BatchSize
          /\ flushed \in 0..MaxAttempts
          /\ stranded \in 0..MaxAttempts
          /\ droppedOff \in 0..MaxAttempts
          /\ droppedFull \in 0..MaxAttempts
          /\ droppedClosed \in 0..MaxAttempts
          /\ attempts \in 0..MaxAttempts

(* Every attempted report is accounted for exactly once. *)
Conservation ==
  attempts = flushed + stranded + droppedOff + droppedFull
             + droppedClosed + buf + batch

BufferWithinCap == buf <= Cap

NoBatchOverflow == batch < BatchSize

OffOrClosedEmpty ==
  (phase = "off" \/ phase = "closed") => (buf = 0 /\ batch = 0)

(* Action properties: hold on every non-stuttering step. *)
NoEnqueueAfterClose ==
  [][(phase \in {"closing", "closed"}) => buf' <= buf]_vars

CountersMonotone ==
  [][flushed' >= flushed /\ stranded' >= stranded
      /\ attempts' >= attempts /\ droppedOff' >= droppedOff
      /\ droppedFull' >= droppedFull
      /\ droppedClosed' >= droppedClosed]_vars

(* Liveness under the fairness assumptions in Spec. *)
BatchEventuallyFlushed == [](batch > 0 ~> batch = 0)
CloseEventuallyCompletes == [](phase = "closing" ~> phase = "closed")

====
