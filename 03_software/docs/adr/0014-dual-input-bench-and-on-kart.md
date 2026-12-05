# ADR-0014. Dual-mode input: engine bench and "on-kart" on a shared measurement core

- Status: **draft (for discussion)**
- Date: 2026-08-03
- Context: feedback from a colleague (quick engine check without removing it from the kart) + the shift to
  relative comparison (decision of 2026-07-28).
- Related: pivot hub-dyno→engine-dyno (ADR-G8), [ADR-0006](0006-retarder-af30-35.md)
  (retarder AF30-35), [ADR-0011](0011-dashboard-canon.md) (option A — source-agnostic),
  [ADR-0012](0012-torque-sensor-digital-uart.md) (2nd channel / engine RPM).

## Context

- The project pivoted **hub-dyno → engine-dyno** (ADR-G8): the engine is removed from the kart and
  mounted on a carriage, driving the stand shaft through a reduction chain. This was done for
  accuracy, repeatability and ease of swapping engines.
- The flip side: to run an engine, it has to be **removed from the kart** — time and labour for
  every test.
- The shift of 2026-07-28: the stand's goal is not absolute figures against the factory, but **relative
  comparison** (an engine against itself over time and against others) on a repeatable
  canonical test; reduction to the shaft uses a fixed η=0.95, stand losses cancel out in
  relative comparison.
- Colleague's feedback: for a quick "anomaly" check and relative comparison it would be nice
  **not to remove the engine**; kart telemetry as a logger; a roller/hydraulics as a cheap
  load.
- **Key observation:** the measurement and control core (retarder + reaction arm +
  load cell + Pico + source-agnostic cockpit/software, option A) **does not depend on what
  drives the shaft**. The software simply controls the retarder and reads torque/RPM.

## Decision (proposed)

Make the stand **dual-mode on a shared core**, with two interchangeable "inputs":

1. **Bench (engine, current):** a carriage for the removed engine → chain to the stand shaft.
   Accurate, repeatable — reference/arbitration.
2. **On-kart:** the assembled kart is secured, the drive axle turns a **roller**
   (or the hub via an adapter) → **the same** retarder and **the same** load cell. The engine is not
   removed, a "race-like" test.

**Shared core (not duplicated):** AF30-35 retarder + PWM current driver; reaction arm +
S-type load cell (HX711); thermocouple; Pico (hold-rpm / hold-torque / sweep control + DAQ);
cockpit and analytics (source-agnostic — option A).

## How it maps onto the software (almost unchanged)

- The cockpit is already source-agnostic — the mode **does not change the interface or the control logic**.
- Add a **"test context"** field to the engine/run (`bench | on-kart`).
- Separate canonical profiles and separate references per context (the absolute numbers differ:
  engine output vs wheel/roller through the full kart transmission).
- Comparison and rules — **strictly within one context** (as now within
  one test template): bench-vs-bench and on-kart-vs-on-kart. Do not mix absolutes.
- RPM: bench — the 60-2 trigger wheel on the shaft (= engine RPM ÷ i). On-kart — engine
  RPM from the spark plug/ignition lead (2nd channel, ADR-0012; the Pico supports it) + roller RPM.
- Reduction — the same fixed-η logic; on-kart it is a lumped "engine→wheel" efficiency, which
  cancels out in relative comparison.

## Consequences

- (+) A quick "race-like" mode **without removing the engine** — far less labour per test;
  alongside it, the accurate bench for reference/arbitration. One expensive set (retarder + sensors +
  Pico + software) serves **both** modes.
- (+) Fits the current philosophy (relative comparison, fixed η) and option A.
- (−) Extra on-kart mechanics: a kart restraint frame + roller (or hub adapter);
  different safety requirements (kart tie-down, guard for the rotating wheel, e-stop).
- (−) On-kart adds transmission and tyre losses/noise → a less "clean" absolute (acceptable for
  relative comparison).
- **Not a rollback of ADR-G8:** the bench remains the reference mode; on-kart is an additional
  quick mode, not a replacement.

## Open questions (to resolve before implementation)

1. **Type of on-kart coupling:** roller (easier to set up; but the tyre means slip, heat, wear) vs
   hub via an adapter (more accurate; but requires removing the wheel + an adapter for the axle).
2. **On-kart load:** the same eddy-current retarder (controllable, preferred) vs
   hydraulics (the colleague's suggestion as "cheaper" — weigh it honestly: slower, water/tank).
3. **On-kart references:** there are no factory "wheel" figures — the baseline is built from the first
   run (reference = the engine/kart itself), comparison is relative only.
4. ~~What the colleague actually has (roller / hub / also a bench)~~ — **clarified 2026-08-17.**
   The example playlist ("Go Kart Engine DYNO Build", EP.5 "**Engine Mount** — Load Cell —
   Sensor Install") is an **engine stand: the engine is removed and mounted**, the same
   class as ours. So "on-kart without removing the engine" is **our** idea (not
   borrowed from the colleague); the real differences in his approach are the load type (he leans towards
   hydraulics) and the DAQ (a kart telemetry logger vs our Pico controller). The on-kart mode
   remains a valid NEW direction, but it has to be worked out from scratch, not as a ready-made
   "second input" from his example.
5. **On-kart safety:** kart restraint, wheel guard, emergency stop.

## Status / next step

Draft for discussion. It does not touch the current bench; it records the architectural principle
**"shared core + interchangeable input"** and the decision points. After discussion — either accept it and open
tasks (roller/hub unit, "context" field in the cockpit, on-kart profiles/references),
or reject it.
