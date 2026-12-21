# CLAUDE.md

## Coding rules

- Use the `ponytail` skill for all coding work. Invoke it at the start of every coding task, including follow-up edits in the same session.
- Write simple code. Write less code. Make the smallest change that fully solves the task.
- Prefer the standard library and plain functions. No reflection, struct-tag magic, or new dependency when a few plain lines do the job.
- Write secure code. Validate input at trust boundaries. Use parameterized SQL only. Never log or hardcode secrets (read them from env). Fail closed on auth errors.
- Do not add comments unless they are really needed (a non-obvious reason, a hidden constraint). Never comment what the code already says.
- Write reusable code. Put shared logic in `pkg/` instead of copying it between services.

## Project

- Design: `ARCHITECTURE.md`
- Tickets: `.scratch/ticket-booking/issues/` (start with its `README.md`)
