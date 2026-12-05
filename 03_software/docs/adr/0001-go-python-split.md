# ADR-G1. Polyglot Go + Python, by the nature of the task

**Decision.** Services/runtime — Go (`services/`, the hostd binary). Analytics — Python (`intelligence/`). The interface between them is Postgres; there are no direct calls. This is not microservices.
