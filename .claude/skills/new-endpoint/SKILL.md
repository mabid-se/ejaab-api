---
name: new-endpoint
description: Add or change a Go API endpoint, contract first. Use for any change to openapi.yaml or to an HTTP handler.
---

# New endpoint

## Steps

1. **Contract first.** Add it to `openapi.yaml` with every response, errors included. Tell the owner which apps will use it. They start when the slice is done here.
2. **Permission.** Write down who may call it. Take the user from the token, never from the request. Test: allowed, wrong role, not logged in, and one user asking for another's data.
3. **Tests, then code,** with the `tdd` skill. The handler reads the request, checks permission, calls one function and writes the response. Rules go in plain functions without database access.
4. **Limits.** Check input size and format on the server. Add rate limits to login, invitations and messages (NFR-036). Read limits and periods from settings, never fixed in code.
5. **Compare** the real response with `openapi.yaml`, field by field.

## Privacy rules that are easy to break

- Return only the fields this viewer may see (`docs/requirements/PRIVACY_AND_VISIBILITY.md`). Build the response field by field; never return a database row.
- Unverified viewers get only age, city and profession.
- Return age, never date of birth, to other users.
- Rejected, hidden, blocked, ended and deleted all give the **same** response, so nobody can tell which it was.
- Never name the failed preference when someone can't send an invitation.
- Sensitive views and every admin action write to the audit log.

## Changing a published endpoint

Adding an optional field is safe. Removing, renaming or changing the meaning of a field breaks the apps: tell the owner which ones first.

## For the owner

Comment each Go idea the first time it appears, and explain any non-obvious choice in one or two plain sentences.
