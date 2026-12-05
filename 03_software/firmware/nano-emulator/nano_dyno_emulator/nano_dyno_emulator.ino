// SPDX-License-Identifier: Apache-2.0
/*
 * Nano HIL plant emulator for the Rotax/KZ/OK dyno stand.
 *
 * Wiring is the verified 2026-06-25 Pico+Nano emulator schematic:
 *   Pico GP0  -> Nano A0 throttle command through RC
 *   Pico GP2  -> Nano A1 brake command through RC
 *   Pico GP5  -> Nano D8 run/ignition
 *   Pico GP6  -> Nano D6 HX711 SCK
 *   Pico GP7  -> Nano D5 MAX31855 SCK
 *   Pico GP10 -> Nano D2 MAX31855 CS
 *   Nano D10  -> Pico GP3 RPM 60-2 through divider
 *   Nano D4   -> Pico GP8 HX711 DOUT through divider
 *   Nano D3   -> Pico GP12 MAX31855 SO through divider
 *
 * Nano is only a plant and sensor-protocol emulator. Fast RPM PID is in Pico.
 */

const uint8_t PIN_THROTTLE_ADC = A0;
const uint8_t PIN_BRAKE_ADC = A1;
const uint8_t PIN_RUN_IN = 8;
const uint8_t PIN_RPM_OUT = 10;
const uint8_t PIN_HX_SCK_IN = 6;
const uint8_t PIN_TC_SCK_IN = 5;
const uint8_t PIN_TC_CS_IN = 2;
const uint8_t PIN_HX_DOUT_OUT = 4;
const uint8_t PIN_TC_SO_OUT = 3;
const uint8_t LED_RUN = 13;

// 2nd measurement channel (engine-dyno) per schematic rev.5:
//   engine torque -> TX-only UART on D11 (PB3) -> divider -> Pico GP9 (UART1 RX).
//     SoftwareSerial is NOT used: it takes PCINT2_vect, which the sensor emulation needs.
//     Receive (Pico GP4 -> Nano D9) is not used. Frame "T,<N·m*10>\n" at 38400.
//   engine rpm    -> D12 (software pulse, 1/rev) -> Pico GP1;  rpm = axle * i
const uint8_t PIN_ENG_TX = 11;       // D11 = PB3 -> divider -> Pico GP9 (torque data)
const uint8_t PB_ENG_TX = 3;         // D11 = PB3 (direct port write for precise timing)
const uint8_t PIN_ENG_RPM_OUT = 12;  // D12 -> Pico GP1 (engine rpm, pulse)
const unsigned int ENG_TX_BIT_US = 26; // 38400 baud (1e6/38400 = 26.04 us)
const float REDUCTION_I = 5.0f;      // engine->axle reduction (== i in firmware/analytics)
const float REDUCTION_ETA = 0.94f;   // chain efficiency (the loss map is built by transmission.py)
unsigned long nextEngEdgeUs = 0;     // software engine-rpm generator on D12
bool engRpmLevel = false;
unsigned long lastEngTxMs = 0;

// TX-only software UART on D11 (PB3); bits are output by the Timer2 ISR (CTC, 2 MHz, 52 ticks = 26 us,
// 38462 baud, 0.16 % error). Previously a byte was sent under cli() (~260 us per byte, ~1.3 ms per
// "T,..." frame): longer than the HX711 SCK phase (~197 us) and MAX31855 (~100 us), so PCINT
// lost edges and sensor frames slipped by bits (torque spikes up to the 400 N·m clamp,
// temperature 25 -> 6.3/3.0/0 °C). Interrupts are no longer disabled; UART edge jitter
// is the duration of another ISR (a few us) against a 13 us half-bit.
volatile uint8_t engTxBuf[16];
volatile uint8_t engTxHead = 0, engTxTail = 0;
volatile uint8_t engTxShift = 0;
volatile int8_t engTxBit = -1;   // -1 idle, 0..7 data, 8 stop bit

ISR(TIMER2_COMPA_vect) {
  if (engTxBit >= 0 && engTxBit < 8) {
    if (engTxShift & 1) PORTB |= _BV(PB_ENG_TX); else PORTB &= ~_BV(PB_ENG_TX);
    engTxShift >>= 1;
    engTxBit++;
    return;
  }
  if (engTxBit == 8) {
    PORTB |= _BV(PB_ENG_TX);                 // stop bit (HIGH)
    engTxBit = 9;
    return;
  }
  // stop bit done (or idle): next byte or stop the timer
  if (engTxTail != engTxHead) {
    engTxShift = engTxBuf[engTxTail];
    engTxTail = (engTxTail + 1) & 15;
    PORTB &= ~_BV(PB_ENG_TX);                // start bit (LOW)
    engTxBit = 0;
  } else {
    engTxBit = -1;
    TIMSK2 &= ~_BV(OCIE2A);
  }
}

void initEngTxTimer() {
  TCCR2A = _BV(WGM21);                       // CTC
  TCCR2B = _BV(CS21);                        // /8 -> 2 MHz
  OCR2A = 51;                                // 52 ticks = 26 us
  TIMSK2 &= ~_BV(OCIE2A);
}

void engTxStr(const char *s) {
  while (*s) {
    uint8_t next = (engTxHead + 1) & 15;
    if (next == engTxTail) break;            // buffer full: drop the tail
    engTxBuf[engTxHead] = (uint8_t)*s++;
    engTxHead = next;
  }
  uint8_t oldSREG = SREG;
  cli();
  if (!(TIMSK2 & _BV(OCIE2A))) {             // transmitter idle: start it
    TCNT2 = 0;
    TIFR2 = _BV(OCF2A);
    engTxBit = -1;
    TIMSK2 |= _BV(OCIE2A);                   // first match in 26 us outputs the start bit
  }
  SREG = oldSREG;
}

const float INERTIA = 1.0f;
const float PEAK_TRQ = 210.0f;
const float AMBIENT = 25.0f;
const float TEMP_LIMIT_HW = 320.0f;
const uint16_t TELEM_HZ = 50;
const uint8_t TEETH = 60;
const uint8_t MISSING = 2;

float omega = 0.0f;
float tempC = AMBIENT;
float throttle = 0.0f;
float brakeCmd = 0.0f;
bool running = false;

unsigned long lastStepUs = 0;
unsigned long lastTelemMs = 0;
// Axle 60-2 generator (period capture on the Pico): rising edge = tooth. A normal pitch P
// is split high=low=P/2; once per rev 2 teeth are missing -> low phase 2.5P (period 3P).
volatile uint16_t rpmHighTicks = 0;    // P/2, tooth high phase (0 => rpm below threshold)
volatile uint16_t rpmLowTicks = 0;     // P/2, normal low interval
volatile uint16_t rpmGapLowTicks = 0;  // 2.5P, low interval of the 60-2 gap
volatile bool     rpmIsHigh = false;
volatile uint8_t  rpmTooth = 0;
volatile bool     rpmGapPending = false;

volatile uint32_t hxWord = 0;
volatile int8_t hxBit = -1;
unsigned long lastHxFrameUs = 0;

volatile uint32_t tcWord = 0;
volatile uint32_t tcPreparedWord = 0;
volatile int8_t tcBit = -1;
volatile uint8_t prevPortD = 0;

const uint8_t PD_TC_CS = 2;
const uint8_t PD_TC_SO = 3;
const uint8_t PD_HX_DOUT = 4;
const uint8_t PD_TC_SCK = 5;
const uint8_t PD_HX_SCK = 6;
const uint8_t PB_RPM_OUT = 2;

float torqueShape(float rpm) {
  float a = exp(-pow((rpm - 2150.0f) / 780.0f, 2.0f));
  float s = 0.42f + 0.58f * a;
  return s < 0.18f ? 0.18f : s;
}

float brakeMax(float rpm) {
  float t = 0.19f * (rpm > 0.0f ? rpm : 0.0f);
  return t > 560.0f ? 560.0f : t;
}

int32_t hxRawFromTorque(float torqueNm) {
  long raw = lround(torqueNm * 1000.0f);
  if (raw > 0x7FFFFF) raw = 0x7FFFFF;
  if (raw < -0x800000L) raw = -0x800000L;
  return (int32_t)raw;
}

uint32_t tcRawFromTemp(float celsius) {
  int16_t q = (int16_t)lround(celsius / 0.25f);
  return ((uint32_t)(q & 0x3FFF)) << 18;
}

void hxSetBitDirect(void) {
  if (hxBit >= 0 && hxBit < 24) {
    if (hxWord & (1UL << (23 - hxBit))) {
      PORTD |= _BV(PD_HX_DOUT);
    } else {
      PORTD &= ~_BV(PD_HX_DOUT);
    }
  } else {
    PORTD |= _BV(PD_HX_DOUT);
  }
}

void hxStartFrame(float torqueNm) {
  uint32_t word = (uint32_t)hxRawFromTorque(torqueNm) & 0xFFFFFFUL;
  noInterrupts();
  hxWord = word;
  hxBit = 0;
  hxSetBitDirect();
  interrupts();
  lastHxFrameUs = micros();
}

void handleHx711(float torqueNm) {
  unsigned long now = micros();
  // Re-arm the frame only when it has been fully sent (hxBit=-1 after the 25th SCK falling edge)
  // OR it has stalled past the timeout. At hxBit==24 the Pico has not yet sent the 25th clock: re-arming
  // in that window (~200 us) counted the 25th falling edge as bit 0 of a new frame -> one-bit shift, the
  // frame tail read as ones (torque spikes like 0xFFFF/0x3FFFF, 400 N·m clamp).
  // The timeout guards against deadlock on a missed edge; it must be noticeably
  // longer than a Pico frame (~5 ms: 25 clocks of ~197 us), otherwise it breaks a normal frame.
  bool idle  = (hxBit < 0);
  bool stuck = (hxBit >= 0) && (now - lastHxFrameUs >= 20000UL);
  if (idle || stuck) {
    hxStartFrame(torqueNm);
  }
}

void tcSetBitDirect(void) {
  if (tcBit >= 0 && tcBit < 32) {
    if (tcWord & (1UL << (31 - tcBit))) {
      PORTD |= _BV(PD_TC_SO);
    } else {
      PORTD &= ~_BV(PD_TC_SO);
    }
  } else {
    PORTD &= ~_BV(PD_TC_SO);
  }
}

void prepareMax31855(float celsius) {
  uint32_t word = tcRawFromTemp(celsius);
  noInterrupts();
  tcPreparedWord = word;
  interrupts();
}

ISR(PCINT2_vect) {
  uint8_t now = PIND;
  uint8_t changed = now ^ prevPortD;

  if ((changed & _BV(PD_HX_SCK)) && !(now & _BV(PD_HX_SCK)) && hxBit >= 0) {
    hxBit++;
    hxSetBitDirect();
    if (hxBit > 24) {
      hxBit = -1;
      PORTD |= _BV(PD_HX_DOUT);
    }
  }

  if (changed & _BV(PD_TC_CS)) {
    if (now & _BV(PD_TC_CS)) {
      tcBit = -1;
      PORTD &= ~_BV(PD_TC_SO);
    } else {
      tcWord = tcPreparedWord;
      tcBit = 0;
      tcSetBitDirect();
    }
  }

  if ((changed & _BV(PD_TC_SCK)) && !(now & _BV(PD_TC_SCK)) && !(now & _BV(PD_TC_CS)) && tcBit >= 0) {
    tcBit++;
    tcSetBitDirect();
  }

  prevPortD = now;
}

void initSensorProtocolInterrupts() {
  prevPortD = PIND;
  PCICR |= _BV(PCIE2);
  PCMSK2 |= _BV(PCINT18) | _BV(PCINT21) | _BV(PCINT22);
}

ISR(TIMER1_COMPA_vect) {
  if (rpmHighTicks == 0) {          // rpm below threshold -> line LOW
    PORTB &= ~_BV(PB_RPM_OUT);
    OCR1A = 65535;
    rpmIsHigh = false;
    rpmTooth = 0;
    rpmGapPending = false;
    return;
  }
  if (!rpmIsHigh) {
    PORTB |= _BV(PB_RPM_OUT);       // rising edge = tooth present
    rpmIsHigh = true;
    OCR1A = rpmHighTicks;
    if (++rpmTooth >= (uint8_t)(TEETH - MISSING)) {
      rpmTooth = 0;
      rpmGapPending = true;         // next LOW = 2 missing teeth (period 3P)
    }
  } else {
    PORTB &= ~_BV(PB_RPM_OUT);      // falling edge
    rpmIsHigh = false;
    OCR1A = rpmGapPending ? rpmGapLowTicks : rpmLowTicks;
    rpmGapPending = false;
  }
  // Recovery from a missed compare: ISR latency (historically a long
  // cli() in the old engTxByte) can delay this ISR so that TCNT1 has already passed the freshly written OCR1A; then
  // the next match would only happen after overflow (~32 ms, 60-2 line freeze).
  // If so, restart the interval (at most one extra period instead of 32 ms).
  if (TCNT1 >= OCR1A) TCNT1 = 0;
}

void initRpmTimer() {
  noInterrupts();
  TCCR1A = 0;
  TCCR1B = 0;
  TCNT1 = 0;
  OCR1A = 65535;
  TCCR1B |= _BV(WGM12);
  TCCR1B |= _BV(CS11);
  TIMSK1 |= _BV(OCIE1A);
  interrupts();
}

void updateRpmGenerator(float rpm) {
  uint16_t hi = 0, lo = 0, gap = 0;
  if (rpm >= 30.0f) {
    // Edge->edge period capture: tooth pitch P = 1/rpm s; 2 MHz timer (0.5 us/tick) ->
    // P/2 = 1e6/rpm ticks. Normal tooth: high=low=P/2. Gap (2 teeth): period 3P,
    // so the gap low phase = 3P - high = 5*(P/2). Capped at 65535 for rpm below ~76
    // (outside the dyno's operating range); the Pico discards the long gap period anyway.
    float halfP = 1000000.0f / rpm;
    float gapLow = 5.0f * halfP;
    if (halfP < 20.0f) halfP = 20.0f;
    if (halfP > 65535.0f) halfP = 65535.0f;
    if (gapLow > 65535.0f) gapLow = 65535.0f;
    hi = (uint16_t)lround(halfP);
    lo = hi;
    gap = (uint16_t)lround(gapLow);
  }

  noInterrupts();
  rpmHighTicks = hi;
  rpmLowTicks = lo;
  rpmGapLowTicks = gap;
  interrupts();
}

void parseCommand(char *line) {
  if (line[0] != 'C') return;
  char *p = strtok(line, ",");
  p = strtok(NULL, ",");
  int mode = p ? atoi(p) : 0;
  p = strtok(NULL, ",");
  int sp = p ? atoi(p) : 0;
  p = strtok(NULL, ",");
  int brake = p ? atoi(p) : 0;
  p = strtok(NULL, ",");
  int run = p ? atoi(p) : 0;

  running = run != 0;
  brakeCmd = constrain(brake, 0, 1000) / 1000.0f;
  if (mode == 2) {
    throttle = constrain(sp, 0, 1000) / 1000.0f;
  }
}

void readSerial() {
  static char buf[64];
  static uint8_t n = 0;
  while (Serial.available()) {
    char c = Serial.read();
    if (c == '\n' || c == '\r') {
      if (n > 0) {
        buf[n] = 0;
        parseCommand(buf);
        n = 0;
      }
    } else if (n < sizeof(buf) - 1) {
      buf[n++] = c;
    } else {
      n = 0;
    }
  }
}

// The Pico outputs PWM commands at 0…3.3 V, while the Nano ADC reference = 5 V, so a full command
// (3.3 V) reads as ~0.70 of full scale. Scale to 0…1 so that throttle/load 1000 =
// full model scale. HIL_ADC_SCALE = 5.0/3.3 ≈ the measured 1/0.70.
const float HIL_ADC_SCALE = 1.0f / 0.70f;
void readHilInputs() {
  float thr = (analogRead(PIN_THROTTLE_ADC) / 1023.0f) * HIL_ADC_SCALE;
  float brk = (analogRead(PIN_BRAKE_ADC) / 1023.0f) * HIL_ADC_SCALE;
  throttle = thr > 1.0f ? 1.0f : (thr < 0.0f ? 0.0f : thr);
  brakeCmd = brk > 1.0f ? 1.0f : (brk < 0.0f ? 0.0f : brk);
  running = digitalRead(PIN_RUN_IN) == HIGH;
}

void setup() {
  pinMode(PIN_THROTTLE_ADC, INPUT);
  pinMode(PIN_BRAKE_ADC, INPUT);
  pinMode(PIN_RUN_IN, INPUT);
  pinMode(PIN_HX_SCK_IN, INPUT);
  pinMode(PIN_TC_SCK_IN, INPUT);
  pinMode(PIN_TC_CS_IN, INPUT_PULLUP);
  pinMode(PIN_RPM_OUT, OUTPUT);
  pinMode(PIN_HX_DOUT_OUT, OUTPUT);
  pinMode(PIN_TC_SO_OUT, OUTPUT);
  pinMode(LED_RUN, OUTPUT);
  pinMode(PIN_ENG_RPM_OUT, OUTPUT);   // 2nd channel: engine rpm (D12 -> GP1)
  digitalWrite(PIN_ENG_RPM_OUT, LOW);
  pinMode(PIN_ENG_TX, OUTPUT);        // 2nd channel: engine torque (D11 -> GP9), TX-only
  digitalWrite(PIN_ENG_TX, HIGH);     // UART idle = HIGH

  digitalWrite(PIN_RPM_OUT, LOW);
  digitalWrite(PIN_HX_DOUT_OUT, HIGH);
  digitalWrite(PIN_TC_SO_OUT, LOW);
  prepareMax31855(tempC);
  initSensorProtocolInterrupts();
  initRpmTimer();
  initEngTxTimer();

  Serial.begin(115200);
  lastStepUs = micros();
  lastHxFrameUs = micros();
}

void loop() {
  readSerial();
  readHilInputs();

  unsigned long now = micros();
  float dt = (now - lastStepUs) * 1e-6f;
  if (dt >= 0.002f) {
    lastStepUs = now;
    if (dt > 0.05f) dt = 0.05f;

    float rpm = omega * 60.0f / (2.0f * PI);
    float thr = running ? throttle : 0.0f;
    float te = thr * PEAK_TRQ * torqueShape(rpm);
    float tb = brakeCmd * brakeMax(rpm);
    float domega = (te - tb - 0.02f * omega) / INERTIA;
    omega += domega * dt;
    if (omega < 0.0f) omega = 0.0f;

    float absorbed = tb * omega;
    tempC += (absorbed * 0.0004f - 0.04f * (tempC - AMBIENT)) * dt;
    if (tempC < AMBIENT) tempC = AMBIENT;
    if (tempC > TEMP_LIMIT_HW) tempC = TEMP_LIMIT_HW;

    digitalWrite(LED_RUN, running ? HIGH : LOW);
  }

  float rpm = omega * 60.0f / (2.0f * PI);
  float tb = brakeCmd * brakeMax(rpm);
  updateRpmGenerator(rpm);
  prepareMax31855(tempC);

  // 2nd channel: engine side (before the reduction). engine = axle * i.
  // Clamp to the contract [0..20000] rpm (like engTrq to [0..100]): the host decoder
  // rejects the WHOLE frame when rpm_engine is out of range.
  float engRpm = rpm * REDUCTION_I;
  if (engRpm < 0.0f) engRpm = 0.0f;
  if (engRpm > 20000.0f) engRpm = 20000.0f;
  float engTrq = (REDUCTION_I * REDUCTION_ETA) > 0.0f ? tb / (REDUCTION_I * REDUCTION_ETA) : 0.0f;
  // Clamp to the contract [0..100] N·m: otherwise under heavy braking (tb up to 560 -> engTrq
  // ~119) the 2.2 T-/D-frame goes out of range and the host decoder rejects the WHOLE frame.
  if (engTrq < 0.0f) engTrq = 0.0f;
  if (engTrq > 100.0f) engTrq = 100.0f;

  // Engine rpm -> software pulse on D12 (1 pulse/rev). Half-period = 30e6/engRpm us.
  if (engRpm >= 150.0f) {
    unsigned long halfUs = (unsigned long)(30000000.0f / engRpm);
    if ((long)(micros() - nextEngEdgeUs) >= 0) {
      engRpmLevel = !engRpmLevel;
      digitalWrite(PIN_ENG_RPM_OUT, engRpmLevel);
      // Advance from the SCHEDULED time, not from micros(): otherwise loop latency
      // accumulates into the period -> frequency reads low (~0.95). Resync if far behind.
      nextEngEdgeUs += halfUs;
      if ((long)(micros() - nextEngEdgeUs) > (long)halfUs) nextEngEdgeUs = micros() + halfUs;
    }
  } else if (engRpmLevel) {
    engRpmLevel = false;
    digitalWrite(PIN_ENG_RPM_OUT, LOW);
    nextEngEdgeUs = micros(); // on resume, without a burst of catch-up toggles
  }

  // Engine torque -> UART (D11, Timer2 ISR, see engTxStr). 10 Hz. Format: "T,<engTrq*10>\n".
  if (millis() - lastEngTxMs >= 100UL) {
    lastEngTxMs = millis();
    char buf[12];
    snprintf(buf, sizeof(buf), "T,%d\n", (int)lround(engTrq * 10.0f));
    engTxStr(buf);
  }
  handleHx711(tb);

  if (millis() - lastTelemMs >= (1000UL / TELEM_HZ)) {
    lastTelemMs = millis();
    float power = tb * omega;
    // Contract 2.2 debug frame: axle + engine channel (for cross-checking on the dyno).
    // Clamp the primary channel to the contract ranges (telemetry.md): the host decoder
    // rejects the whole frame outside them (tb under heavy braking > 400 N·m).
    Serial.print("D,");
    Serial.print(constrain((int)lround(rpm), 0, 16000));        Serial.print(',');
    Serial.print(constrain((int)lround(tb * 10.0f), -500, 4000)); Serial.print(',');
    Serial.print(constrain((int)lround(power), 0, 120000));      Serial.print(',');
    Serial.print(constrain((int)lround(tempC * 10.0f), -400, 10000)); Serial.print(',');
    Serial.print((int)lround(throttle * 1000.0f)); Serial.print(',');
    Serial.print(running ? 2 : 0);         Serial.print(',');
    Serial.print((int)lround(engTrq * 10.0f)); Serial.print(',');
    Serial.println((int)lround(engRpm));
  }
}
