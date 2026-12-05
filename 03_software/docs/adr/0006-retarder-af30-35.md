# ADR-0006. Retarder: AF50-55 → AF30-35

> Assign the actual number in `03_software/docs/adr/` (the next one in sequence).

**Status:** Accepted — 2026-06-22, agreed by the project author.
**Scope:** hardware (HW), absorber unit, 3D assembly `04_cad_3d/`.

## Context

Stand requirements (kart engines): torque on the shaft up to ~200 N·m (peak),
shaft speed 2500–2800 rpm, power on the shaft up to ~60 kW (~80 hp).

The originally chosen retarder **Telma AF50-55** (601 N·m, 157 kW at
2500 rpm, 95 kg) gives a margin of ×3.0 in torque and ×2.7 in power — excessive
for this task, with considerable mass and size (363×375 mm).

## Decision

Switch to the **Telma AF30-35** — the smallest model of the AF range in selector guide TL117000:

| Parameter | Required | AF30-35 | AF50-55 (previous) |
|---|---|---|---|
| Max. braking torque | ~200 N·m | 350 N·m (×1.75) | 601 N·m (×3.0) |
| Power @2500 rpm | ~60 kW | 89 kW (×1.5) | 157 kW (×2.7) |
| Mass | — | 58 kg | 95 kg |
| Dimensions H×W×L (mm) | — | 300×340×210 | 363×375×222 |

Unchanged: **UCP210** trunnion bearings, **UCP208** shaft bearings,
shaft ⌀40, flywheel ⌀450, **S-type 100 kg load cell** (reaction force
200 N·m / 0.3 m ≈ 667 N ≈ 68 kgf — within range), reaction arm L=300 mm, rod end M12.

## Consequences

- Retarder mass −39 % (95 → 58 kg); trunnions and frame are unloaded.
- The retarder envelope in 3D is updated (components `03_rotor`, `04_korpus`),
  built from the exact AF30-35 dimension callouts: octagonal housing 340×300, axial 192,
  rotor-to-rotor 210, rotor ⌀≈290 (index 3 → 251–300 mm), terminal box 80×97.
- The envelope remains a **placeholder** `[no OEM 3D]` — there is no official Telma STEP model;
  request exact geometry from Telma for the specific suffix.
- Trunnions/frame are kept for now with margin for the previous mass. Lightening the
  structure for 58 kg — a separate ADR if needed.
- Physics caveat: the torque of an eddy-current retarder grows with
  speed — at low RPM torque is small; transient/inertial modes are handled by the
  flywheel. At the working 2500–2800 rpm the AF30-35 is close to nominal.
- If formal thermal confirmation for the test cycle is required —
  fill in the Telma duty-cycle form (FI002DP).

## Files

- `04_cad_3d/final_assemblies/Module_B_stand.step` — final stand assembly with the AF30-35.
- `01_mechanics/final/renders/Module_B_retarder.png` — preview of the retarder unit.
