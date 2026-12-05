# Safety

**Read this before you build or run anything from this repository.**

## The hazards

- An engine on the stand turns at 14,000 to 16,000 rpm. The chain, the stand shaft
  and the flywheel store a lot of energy; a broken chain or a loose part leaves the
  stand at high speed.
- The eddy-current retarder converts the engine's full power into heat. Its rotor and
  housing get very hot during and after a run.
- A running engine produces exhaust gas, noise and fuel vapour.

## Minimum rules

- Run tests only with guards fitted over the chain, the shaft, the flywheel and every
  other rotating part.
- Keep the hardware emergency stop within reach of the operator. It must break the
  ignition and the retarder current directly, independent of any software.
- Stay out of the plane of rotation while the engine runs. Nobody stands next to the
  stand during a run.
- Let the retarder cool down before touching it. Keep its cooling working during
  every run.
- Run the engine only in a ventilated area, with fire safety equipment at hand.

## Before the first start

Check every protection listed in the safety sections of the documentation, one by
one, before the first run with an engine:

- hardware emergency stop (USER_MANUAL.md, sections 3.5 and 9);
- firmware protections: command watchdog, overspeed and overtemperature trips,
  broken-thermocouple handling;
- the host safety supervisor (`03_software/docs/ops/host_safety_supervisor.md`);
- the cockpit interlocks (one test operator at a time, manual control locked during
  a test program).

## No warranty

This project is published as is, without any warranty. The mechanical design has
not been fabricated or tested; the software has been verified only on a
hardware-in-the-loop bench without an engine. The author accepts no responsibility
for the consequences of building or operating a stand based on this project. You
build and run it at your own risk and are responsible for complying with the safety
rules that apply where you use it.

See also the disclaimer sections of the licenses in [LICENSES/](LICENSES/).
