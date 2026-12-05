# Stand_HIL_schematic.md — dyno-stand HIL emulator: HW↔SW contract (Pico ↔ Nano)

An unambiguous description of the emulator's electrical circuit for the programmer/assistant who writes the
firmware and sets up the virtual stand. The document defines: the purpose of every pin, the direction
(input/output) on both sides, signal encoding, SDK setup and the stand model — so that **the dashboard gets
correct telemetry from the Pico**, and the Pico gets correct signals from the emulator (Nano).

Hardware circuit — `02_electronics/Emulator_schematic_EN.png/.svg`. This document is its software contract.

---

## 1. Architecture and data flow

Two microcontrollers on one breadboard:

- **Pico W (3.3 V)** — the "production" DAQ/control board. Its firmware is the same one that goes onto the
  real stand: it issues commands (throttle, brake/load, ignition), reads the sensors (rpm from the 60-2
  trigger wheel, torque from the load cell via HX711, temperature via MAX31855), computes torque/power,
  holds rpm with a PID loop, and publishes telemetry to the **dashboard over MQTT**.
- **Arduino Nano (5 V)** — **plant emulator (virtual stand)**. It accepts the Pico's commands and returns
  sensor signals as if it were a real stand (engine + flywheel + retarder + load cell + thermocouple). The
  Pico firmware does not change — that is the whole point of HIL.

```
DASHBOARD  <--MQTT-->  PICO W (3.3V)  <--breadboard-->  NANO (5V, emulator)
  commands  -------> throttle/brake/ign -> (PWM/digital) -> ADC/digital -> stand model
  telemetry <------- rpm,torque,power,T <- sensors <- (rpm, HX711, MAX31855)
```

**The main direction rule (Pico safety):** the Pico is NOT 5 V tolerant.
- Everything the **Pico drives** (3.3 V) into the Nano → directly or via RC (3.3 V into a 5 V Nano input is fine).
- Everything the **Nano outputs** (5 V) to the Pico → ONLY via a 5→3.3 V divider.
- On the "direct" lines the Nano pins **must be inputs**. If even one becomes an output (5 V), the Pico burns.

---

## 2. Pin map — the single source of truth

| Signal | Pico pin | Dir. (Pico) | Link on the board | Nano pin | Dir. (Nano) | Level/type |
|---|---|---|---|---|---|---|
| **throttle** | GP0 | **OUTPUT** PWM | R1 4.7k + C1 10µF (LPF) | A0 | **INPUT** ADC | analog 0–3.3 V |
| **brake** (load) | GP2 | **OUTPUT** PWM | R2 4.7k + C2 10µF (LPF) | A1 | **INPUT** ADC | analog 0–3.3 V |
| **rpm** | GP3 | **INPUT** capture | divider R4 2.2k / R3 3.9k | D10 | **OUTPUT** | 60-2 pulses, 5 V |
| **run/ign** (ignition) | GP5 | **OUTPUT** digital | direct | D8 | **INPUT** | level 3.3→5 V |
| **hx_sek** (HX711 clock) | GP6 | **OUTPUT** digital | direct | D6 | **INPUT** | clock 3.3 V |
| **spi_sek** (SPI clock) | GP7 | **OUTPUT** digital | direct | D5 | **INPUT** | clock 3.3 V |
| **max_cs** (MAX select) | GP10 | **OUTPUT** digital | direct | D2 | **INPUT** | level 3.3 V |
| **hx_dt** (HX711 data) | GP8 | **INPUT** digital | divider R5 2.2k / R6 3.9k | D4 | **OUTPUT** | data 5 V |
| **miso** (MAX data) | GP12 | **INPUT** digital | divider R7 2.2k / R8 3.9k | D3 | **OUTPUT** | data 5 V |
| **GND** | GND ×4 | — | common trace | GND | — | 0 V |

Direction summary (for pin assignment in software):
- **Pico OUTPUTS:** GP0, GP2 (PWM); GP5, GP6, GP7, GP10 (digital/clocks/CS).
- **Pico INPUTS:** GP3 (rpm), GP8 (HX711 data), GP12 (MAX data).
- **Nano INPUTS:** A0, A1, D8, D6, D5, D2.
- **Nano OUTPUTS:** D10, D4, D3.
- Directions must not be changed — they are fixed by the circuit (dividers/direct lines).

---

## 3. Signal semantics and encoding

### 3.1 throttle / brake (GP0/GP2 → A0/A1) — Pico→Nano commands
- The Pico generates **PWM** (duty 0–100 %); the RC filter (τ = 4.7k·10µF ≈ **47 ms**) smooths it into a
  DC voltage of **0–3.3 V**. PWM frequency ≥ **1 kHz** (period ≪ τ).
- The Nano reads the **ADC** (10 bit). With a 5 V reference, 3.3 V = **~675 counts** = 100 %.
  Formula: `cmd_pct = adc_raw / 675 * 100` (clamped to 0–100). Optionally feed 3.3 V to the Nano AREF for
  full scale — then `cmd_pct = adc_raw / 1023 * 100`.
- Meaning: `throttle` — throttle position 0–100 %; `brake` — commanded retarder load 0–100 % (coil current).

### 3.2 rpm (D10 → GP3) — Nano→Pico rpm sensor
- The Nano generates a **digital pulse train imitating a 60-2 trigger wheel**: 58 teeth + 2 missing (for
  synchronization), 5 V. Tooth frequency `f = 58 * rpm / 60` Hz; once per revolution — 2 teeth missing.
- The Pico reads it through the divider (amplitude at GP3 ≈ 3.3 V), measures period/frequency (capture/IRQ on
  the edge), detects the gap → rpm and phase. If the Pico decoder only needs a frequency counter, a plain
  train `f = 58*rpm/60` is acceptable; to fully exercise the production decoder, generate the 60-2 gap.

### 3.3 HX711 — torque (load cell). Clock hx_sek (D6←GP6), data hx_dt (D4→GP8)
- HX711 protocol (NOT SPI), bit-bang: DOUT (hx_dt) idles HIGH and drops LOW when data is ready;
  then the Pico issues **25 PD_SCK pulses** (hx_sek); on each edge the HX711 outputs one bit of a **24-bit
  signed** value (MSB first); the 25th pulse sets the gain (gain=128, channel A).
- **The Nano emulates the HX711:** holds D4=HIGH, periodically (e.g. at **80 Hz**) signals "ready" (D4→LOW),
  and on each D6 edge (clock from the Pico) shifts the next bit of the 24-bit torque value onto D4.
- Pico: GP6 — clock output (bit-bang), GP8 — data input. Reads 24 bits and applies the calibration
  `counts → kg → N → torque = force · 0.3 m`.
- **Scale matching:** the emulator encodes force the same way the Pico is calibrated. Define a common factor
  `K_hx` [counts/N]; emulator: `counts = K_hx * F_sim`; Pico: `F = counts / K_hx`. One K_hx for both.

### 3.4 MAX31855 — retarder temperature. Clock spi_sek (D5←GP7), CS max_cs (D2←GP10), data miso (D3→GP12)
- The MAX31855 is read-only SPI (no MOSI). Pico: CS↓ (max_cs), 32 SCK clocks (spi_sek), reads 32 bits
  on MISO. Format: bits[31:18] — 14-bit thermocouple temperature (0.25 °C/LSB, signed); bit[16] — fault;
  bits[15:4] — 12-bit cold-junction temperature (0.0625 °C/LSB); bits[2:0] — OC/SCG/SCV flags.
- **The Nano emulates the MAX31855:** while CS=LOW (D2), on SCK edges (D5) it shifts 32 bits onto D3 (MISO),
  encoding the modelled retarder temperature in the thermocouple field and a plausible cold junction (~25 °C),
  flags=0.
- Pico: GP7 — clock output, GP10 — CS output, GP12 — data input. **Software SPI (bit-bang)** — see §4.

### 3.5 run/ign (D8←GP5) — ignition/run
- Digital level. Pico GP5 — output. Nano D8 — input. HIGH = engine running; LOW = stopped
  (the emulator drops rpm to 0/idle).

---

## 4. Pico setup (SDK)

**Important about SPI.** On the RP2040 the user pins **do not map onto a single hardware SPI block**:
GP12 is the MISO of SPI1, but the SPI1 SCK = GP10 (and our GP10 = CS), while SCK is on GP7 (which is SPI0 MOSI).
Therefore **the MAX31855 and HX711 are read with a software (bit-bang) protocol**; hardware SPI is not used.
That is fine: both buses are slow. **Keep the clock ≤ ~100 kHz** (so the Nano can respond in its ISR, §5).

Per-pin setup (MicroPython; the same modes in the C SDK):

```python
from machine import Pin, PWM, ADC
import time

# --- Command OUTPUTS (PWM -> RC -> analog) ---
throttle = PWM(Pin(0)); throttle.freq(2000)   # GP0  0..65535 = 0..100%
brake    = PWM(Pin(2)); brake.freq(2000)       # GP2
def set_pct(pwm, pct): pwm.duty_u16(int(max(0,min(100,pct))/100*65535))

# --- Digital OUTPUTS: ignition, clocks, CS ---
run_ign = Pin(5,  Pin.OUT, value=0)   # GP5  run/ign
hx_sck  = Pin(6,  Pin.OUT, value=0)   # GP6  HX711 PD_SCK (bit-bang)
spi_sck = Pin(7,  Pin.OUT, value=0)   # GP7  MAX SCK (bit-bang)
max_cs  = Pin(10, Pin.OUT, value=1)   # GP10 MAX CS (active LOW)

# --- Sensor INPUTS ---
rpm_in  = Pin(3,  Pin.IN)             # GP3  60-2, edges via IRQ
hx_dout = Pin(8,  Pin.IN)             # GP8  HX711 DOUT
miso    = Pin(12, Pin.IN)             # GP12 MAX31855 SO
```

**rpm (GP3):** edge interrupt, measure the period between teeth, detect the 60-2 gap:
```python
rpm_in.irq(trigger=Pin.IRQ_RISING, handler=on_tooth)  # accumulate timestamps, gap -> revolution
```

**HX711 (GP6 clock, GP8 data):** standard bit-bang driver:
```python
def hx711_read():
    while hx_dout.value(): pass          # wait for ready (DOUT=LOW)
    v = 0
    for _ in range(24):
        hx_sck.value(1); v = (v<<1) | hx_dout.value(); hx_sck.value(0)
    hx_sck.value(1); hx_sck.value(0)     # 25th pulse (gain=128)
    if v & 0x800000: v -= 0x1000000      # sign
    return v                              # counts -> force/torque via K_hx
```

**MAX31855 (GP7 clock, GP10 CS, GP12 data):** software SPI reading 32 bits:
```python
def max31855_read():
    max_cs.value(0); w = 0
    for _ in range(32):
        spi_sck.value(1); w = (w<<1) | miso.value(); spi_sck.value(0)
    max_cs.value(1)
    tc = (w >> 18) & 0x3FFF
    if tc & 0x2000: tc -= 0x4000
    return tc * 0.25                      # thermocouple °C
```

Apply dashboard commands to the outputs: `set_pct(throttle, cmd.throttle)`, `set_pct(brake, cmd.brake)`,
`run_ign.value(cmd.run)`.

---

## 5. Nano setup (virtual-stand emulator)

Pins (Arduino):
```cpp
// Command INPUTS
const int A_THROTTLE=A0, A_BRAKE=A1;     // analogRead, default 5V reference
const int RUN_IGN=8;                      // D8 input
const int HX_SCK=6, SPI_SCK=5, MAX_CS=2;  // D6/D5/D2 inputs (clocks/CS from the Pico)
// Sensor OUTPUTS
const int RPM_OUT=10;                     // D10 60-2 pulses
const int HX_DT=4;                        // D4 HX711 DOUT
const int MISO_OUT=3;                     // D3 MAX31855 SO
void setup(){
  pinMode(RUN_IGN,INPUT); pinMode(HX_SCK,INPUT); pinMode(SPI_SCK,INPUT); pinMode(MAX_CS,INPUT);
  pinMode(RPM_OUT,OUTPUT); pinMode(HX_DT,OUTPUT); digitalWrite(HX_DT,HIGH); pinMode(MISO_OUT,OUTPUT);
}
```

**CRITICAL:** `RUN_IGN, HX_SCK, SPI_SCK, MAX_CS` are always **INPUT** (they carry 3.3 V from the Pico; that is fine).
`RPM_OUT, HX_DT, MISO_OUT` are **OUTPUT** (5 V, going to the Pico through a divider). Mixing up a direction = frying the Pico.

Protocol emulation (slave) — on clock-edge interrupts (PCINT), Pico clock ≤ ~100 kHz:
- **HX711:** every ~12.5 ms (80 Hz) set `HX_DT=LOW` (ready); on `HX_SCK` edges shift out the
  bits of the 24-bit `counts = K_hx * F_sim` (MSB first); after 24 bits — back to HIGH.
- **MAX31855:** while `MAX_CS==LOW`, on `SPI_SCK` edges shift the 32-bit word (temperature in bits[31:18] =
  `round(T_sim/0.25)`) onto `MISO_OUT`.
- **rpm:** a hardware timer generates `RPM_OUT` at `58*rpm/60`, with 2 teeth missing once per revolution.

---

## 6. Virtual-stand model (what the Nano computes)

A minimal but physical model, so the dashboard sees a realistic stand. Integration step ~1 kHz.

Inputs: `thr` (0–1, throttle), `brk` (0–1, brake/current), `run` (0/1). State: `ω` (rad/s), `T` (°C).

- **Engine torque:** `Te = run * thr * Tmax * shape(ω)` (Tmax ~ class torque; shape — a simplified
  curve, may be =1 as a first approximation).
- **Retarder torque (load):** `Tb = brk * Kb * ω` (eddy-current ∝ current·rpm).
- **Flywheel dynamics:** `I·dω/dt = Te − Tb`, where `I ≈ 0.95 kg·m²` (flywheel+rotor). → rpm = ω·60/2π.
- **Load cell:** the reaction on the arm = absorbed torque `Tb` → force `F_sim = Tb / 0.3` → `counts = K_hx·F_sim`.
- **Temperature:** `C·dT/dt = P − k·(T − Tamb)`, where `P = Tb·ω` (absorbed power), `Tamb≈25°C`. → MAX31855.

Behaviour: with `run=1` and `thr>0`, rpm rises until `Te=Tb`; the Pico PID drives `brake` to hold the
target rpm; torque = brake reaction (from the load cell); power = `Tb·ω`; temperature rises under load.
This way the dashboard gets correct, mutually consistent signals.

---

## 7. Flow to the dashboard (Pico → MQTT)

The Pico reads the emulated sensors, computes and publishes (transport — MQTT, see ADR-0004 (MQTT transport)):

- **Telemetry** `stand/<id>/telemetry` (10–50 Hz), JSON:
  `{"rpm":..., "torque_Nm":..., "power_kW":..., "temp_C":..., "throttle_pct":..., "brake_pct":..., "state":"run|idle|stop"}`
  where `torque_Nm = (hx_counts/K_hx)·0.3`; `power_kW = torque_Nm·ω/1000`; `rpm` — from 60-2; `temp_C` — from the MAX.
- **Commands** `stand/<id>/cmd` (from the dashboard): `{"throttle_pct":..., "target_rpm":... | "brake_pct":..., "run":0|1, "mode":"steady|sweep|inertia"}`.
  The Pico applies: throttle/ignition directly; load — PID on `target_rpm` (drives `brake`) or direct `brake_pct`.

The dashboard's "correct signals from the Pico" = this telemetry, derived from the emulator signals.
Calibration must match: one `K_hx` [counts/N] and a 0.3 m arm on the Nano (encoding) and the Pico (decoding).

---

## 8. Virtual-stand bring-up checklist

1. Flash the Nano emulator; pin directions strictly per §5 (do not mix up inputs/outputs).
2. Flash the Pico; pins per §4; SPI/HX — bit-bang, clock ≤ ~100 kHz.
3. Match the constants on both: `K_hx` [counts/N], arm `0.3 m`, `Tmax`, `Kb`, `I=0.95`, rpm scale (58 teeth).
4. Check the throttle/brake ADC scale (3.3 V = 100 %; 675 counts with a 5 V reference).
5. Start MQTT; make sure `stand/<id>/telemetry` reports non-zero rpm/torque with `run=1, throttle>0`.
6. Run the scenario: throttle↑ → rpm↑ → PID holds target_rpm with the brake → torque/power/temperature on the dashboard.

---

## 9. Safety (repeated, critical)

- Pico = 3.3 V, not 5 V tolerant. At the Pico inputs (GP3, GP8, GP12) the signal arrives **only through a divider**.
- On the "direct" lines (run/ign, hx_sek, spi_sek, max_cs) the Nano pins are **strictly inputs**. Any of them
  configured as an output (5 V) will kill the corresponding Pico GP.
- A common GND is mandatory (common trace). Each board has its own supply (USB); join only GND.
