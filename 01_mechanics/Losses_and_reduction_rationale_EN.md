# Reduction of torque to the crankshaft and losses — rationale

> Decision 2026-07-28. RU (`Losses_and_reduction_rationale_EN.md`) is canon; this is a draft translation.

Torque is taken off the retarder reaction lever (torque at the stand shaft). It is reduced to the
crankshaft with a **fixed transmission efficiency η = 0.95** (a nominal ~5 % loss in chain and bearings) —
and only for comparison against the class reference. Neither an inline torque sensor on the engine shaft
(TorqSense RWT420) nor a coast-down measurement of stand inertia and loss map is used for routine work.

**Why this is enough.** The stand's primary use is not "guess the absolute versus the factory figure" but
**relative** comparison: an engine against itself over time (wear, finding optimal settings) and an engine
against the team's other engines (picking a candidate for a race). Every run is on the same stand under the
same **canonical test**, so the stand inertia `I` and efficiency `η` enter every run identically and
**cancel** in the ratio "run A / run B". Knowing them precisely improves neither state-change detection nor
ranking — only test **repeatability** matters, not absolute accuracy.

**Why not the RWT420.** The inline sensor is an extra elastic-inertial insert with two couplings (torsional
resonances, fatigue at FSD 50 Nm, a ~$2k "fuse" on a two-stroke seizure), realignment on every engine swap,
and factory calibration. It adds nothing to relative comparison while adding cost and risk. It stays a distant
**option** for one-off arbitration/acceptance (the 2nd UART channel is already routed).

**Why not measure inertia/losses by coast-down.** Same logic: `I` and drivetrain losses are constant
systematic factors that cancel in relative comparison. Building a loss map `M₀(n)` or a precise `I` for the
sake of an absolute that is itself only a rough reference (the factory target is given with no method and no
uncertainty) is unnecessary.

**What actually matters instead of η precision.** (1) **Repeatability** of the canonical test — same warm-up,
same setpoint sequence, full coverage of regimes. (2) **Air-condition correction** (temperature, pressure —
SAE J1349): comparing on different days, air density alone shifts output by several percent, and without a
correction a "state change" may just be the weather. That is cheaper and more important than any work on η.
The class score then stays an honest **rough reference**, not a claim to the absolute.
