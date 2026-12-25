# Progress: ejaab-api

Update this file at the end of every slice.

## Done

- **Starter (M0):** `GET /health` with a test, `openapi.yaml`, `settings` migration (run on `ejaab-dev`), GitHub tests. Docker files are written but not tested.
- **S1.1.3:** Error format, request log, crash handling, `GET /health/ready`, and sqlc with the first database connection.

## Next

Do these in order. For each slice, publish the endpoints in `openapi.yaml` before writing the code, so mobile and admin can start.

1. **S1.5.1** Settings store (needed by S1.3.3)
2. **S1.2.1** Email code login. Unblocks `ejaab-mobile`
3. **S1.4.1** Admin two-step login. Unblocks `ejaab-admin`
4. Then the rest of M1, in the order in `docs/milestones/M1-foundation-and-access.md`

## Waiting

- Brevo account and email key, needed to send real login codes in S1.2.1 (owner)
