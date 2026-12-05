# Cockpit (web UI + Python API)

Self-contained web dashboard used to show the stand end-to-end without the full
Go/PostgreSQL stack. It simulates the stand in the browser (or reads live
telemetry over MQTT) and exercises the whole workflow: live cockpit, run
recording, per-class factory-target comparison, a deterministic rules engine,
and an optional AI assistant (run debrief + technical chat).

- `index.html` — the dashboard (single file, vanilla JS).
- `rotax_api.py` — backend API (Python standard library only: `http.server` +
  `sqlite3` + `urllib`). Stores engines, runs and analysis in SQLite.
- `config.example.yaml` — configuration template. **Secrets live in `config.yaml`,
  which is gitignored and never committed.**

## Run

```bash
cp config.example.yaml config.yaml       # then edit config.yaml (see below)
python3 rotax_api.py                       # serves the cockpit and its API on 127.0.0.1:8770
```

Open `http://127.0.0.1:8770/` and sign in with a login from `config.yaml`. With no
stand connected the cockpit simulates the stand in the browser.

Behind a reverse proxy: serve `index.html` as a static file and pass `/api/` to the
API without stripping the prefix (nginx: `location /api/ { proxy_pass http://127.0.0.1:8770; }`).
Environment overrides: `ROTAX_API_PORT`, `ROTAX_DB` (SQLite path, default `rotax.db`
next to the script), `ROTAX_CONFIG` (config file path, default `config.yaml` next to the script).

## Connect the AI assistant

The AI assistant (plain-language run debrief + the scoped technical chat) is
**off until you provide an API key** — no token ships in this package.

1. Get an Anthropic API key.
2. Put it in `config.yaml`:

   ```yaml
   llm:
     api_key: "sk-ant-..."      # your key
   model: claude-haiku-4-5      # or another Claude model
   ```
3. Restart `rotax_api.py`. On startup it probes the key; the dashboard's AI badge
   turns on when the assistant is reachable. With an empty `api_key` the
   dashboard runs normally and the assistant is simply disabled.

## Credentials

Login users and passwords are set in `config.yaml` under `auth:` (a full-control
`tester` and a read-only `observer`). **Change the `CHANGE-ME` placeholders**
before exposing the dashboard.
