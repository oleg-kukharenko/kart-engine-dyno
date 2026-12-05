# Security policy

## Reporting a vulnerability

Please do not report security problems in public issues or discussions.

Use GitHub's private vulnerability reporting instead: open the **Security** tab of
this repository and choose **Report a vulnerability**. The report stays private
between you and the maintainer until a fix is published.

Please include:

- which part is affected (firmware, `hostd`, cockpit API, Compose stack, docs);
- the version or commit;
- steps to reproduce, and what an attacker could do with it.

You will get an answer in the advisory thread. This is a one-person project, so
please allow some time.

## Scope

In scope: the code and configuration in this repository, including authentication
and role checks in `hostd` and the cockpit API, the MQTT broker setup, the Wi-Fi
provisioning page of the firmware, and anything that could make the stand ignore a
stop command.

Out of scope: deployments that expose the services without the reverse proxy, TLS and
authentication described in `03_software/docs/ops/`, and third-party components
(report those to their projects).

## Secrets

The repository contains no real credentials. Every password, token and API key in
examples is a placeholder (`change-me`, `CHANGE-ME`, `CHANGE_ME_*`). Real values live
in gitignored files: `03_software/deploy/.env`, `03_software/demo/config.yaml`,
`03_software/firmware/pico-daq/.env`. If you find something that looks like a live
secret, report it as above.
