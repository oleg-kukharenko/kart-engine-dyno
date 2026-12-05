// SPDX-License-Identifier: Apache-2.0
const uint8_t PIN_THROTTLE_ADC = A0;
const uint8_t PIN_BRAKE_ADC = A1;
const uint8_t PIN_RUN_IN = 8;
const uint8_t PIN_HX_SCK_IN = 6;
const uint8_t PIN_TC_SCK_IN = 5;
const uint8_t PIN_TC_CS_IN = 2;
const uint8_t PIN_HX_DOUT_OUT = 4;
const uint8_t PIN_TC_SO_OUT = 3;

uint32_t hxRise = 0;
uint32_t hxFall = 0;
uint32_t tcRise = 0;
uint32_t tcFall = 0;
uint32_t csLow = 0;
uint32_t csHigh = 0;
bool prevHx = false;
bool prevTc = false;
bool prevCs = true;
unsigned long lastPrintMs = 0;

void setup() {
  pinMode(PIN_THROTTLE_ADC, INPUT);
  pinMode(PIN_BRAKE_ADC, INPUT);
  pinMode(PIN_RUN_IN, INPUT);
  pinMode(PIN_HX_SCK_IN, INPUT);
  pinMode(PIN_TC_SCK_IN, INPUT);
  pinMode(PIN_TC_CS_IN, INPUT_PULLUP);
  pinMode(PIN_HX_DOUT_OUT, OUTPUT);
  pinMode(PIN_TC_SO_OUT, OUTPUT);

  // Force HX711 "data ready" so Pico must emit GP6 clocks during diagnostics.
  digitalWrite(PIN_HX_DOUT_OUT, LOW);
  digitalWrite(PIN_TC_SO_OUT, LOW);
  prevHx = digitalRead(PIN_HX_SCK_IN) == HIGH;
  prevTc = digitalRead(PIN_TC_SCK_IN) == HIGH;
  prevCs = digitalRead(PIN_TC_CS_IN) == HIGH;
  Serial.begin(115200);
}

void loop() {
  bool hx = digitalRead(PIN_HX_SCK_IN) == HIGH;
  bool tc = digitalRead(PIN_TC_SCK_IN) == HIGH;
  bool cs = digitalRead(PIN_TC_CS_IN) == HIGH;

  if (hx != prevHx) {
    if (hx) hxRise++; else hxFall++;
    prevHx = hx;
  }
  if (tc != prevTc) {
    if (tc) tcRise++; else tcFall++;
    prevTc = tc;
  }
  if (cs != prevCs) {
    if (cs) csHigh++; else csLow++;
    prevCs = cs;
  }

  unsigned long now = millis();
  if (now - lastPrintMs >= 200) {
    lastPrintMs = now;
    digitalWrite(PIN_HX_DOUT_OUT, LOW);
    Serial.print("X,");
    Serial.print(hxRise); Serial.print(',');
    Serial.print(hxFall); Serial.print(',');
    Serial.print(tcRise); Serial.print(',');
    Serial.print(tcFall); Serial.print(',');
    Serial.print(csLow); Serial.print(',');
    Serial.print(csHigh); Serial.print(',');
    Serial.print(analogRead(PIN_THROTTLE_ADC)); Serial.print(',');
    Serial.print(analogRead(PIN_BRAKE_ADC)); Serial.print(',');
    Serial.println(digitalRead(PIN_RUN_IN) == HIGH ? 1 : 0);
  }
}
