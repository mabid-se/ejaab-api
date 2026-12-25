# Resend setup

Resend sends our login codes by email. The free plan allows 100 emails a day and 3,000 a month. The daily limit resets at midnight UTC (5 am in Pakistan).

Never put a real key in this file, in Git or in a chat. Real values go only in `.env`.

*Checked against Resend's documentation on 2026-12-25.*

## 1. Create the account

Sign up at [resend.com](https://resend.com). Use an email you can read: until our domain is verified, Resend delivers **only to that address**.

## 2. Create the API key

1. Open [API Keys](https://resend.com/api-keys) and click **Create API Key**.
2. Name it `ejaab-dev` and choose **Sending access**, so the key can do nothing except send.
3. Copy it now: Resend shows it only once. If you lose it, create a new one.

Use a separate key for production.

## 3. Fill in `.env`

Make the secret key in Git Bash (it does not come from Resend): `openssl rand -hex 32`

```
JWT_SECRET=<the result of that command>
RESEND_API_KEY=<the key from step 2>
EMAIL_FROM=onboarding@resend.dev
```

`onboarding@resend.dev` is Resend's test sender. Write only the address: the API adds the name "Ejaab".

## 4. Test it

Run `goose up` once, to create the login tables, then `go run .`. In Git Bash, with **the email of your Resend account**:

```bash
curl -i localhost:8080/api/v1/auth/email-code -d '{"email":"you@example.com"}'
```

Expect `204` and an email within a minute; check spam too. Then, within 10 minutes:

```bash
curl -i localhost:8080/api/v1/auth/email-code/verify -d '{"email":"you@example.com","code":"123456"}'
```

Expect `200` with two tokens. The tokens are private, so don't share them.

## 5. Before real users: verify `ejaab.app`

1. Open [Domains](https://resend.com/domains), click **Add Domain** and enter `ejaab.app`.
2. Choose the region **Ireland (eu-west-1)**. Changing it later means adding the domain again.
3. Copy the DNS records exactly as Resend shows them to where the domain's DNS is managed (Cloudflare, DEC-170).
4. Wait until Resend shows the domain as verified: often 15 minutes, at most 72 hours. Then add the DMARC record it suggests. If the domain already has one, change that one instead.
5. Set `EMAIL_FROM=login@ejaab.app` and restart the API.

**Privacy:** the region only decides where emails are sent from. Resend keeps account data, including logs and email details, in the US. Decide whether this is acceptable before real users join (NFR-SEC-034).

## Problems

The API answers `503` when an email can't be sent. The log gives the reason:

| In the log | Cause and fix |
|---|---|
| `resend answered 401` | The key is wrong or missing. Create a new one |
| `resend answered 403` | You used the test sender for an email that isn't your own, or the domain of `EMAIL_FROM` is not verified |
| `resend answered 429 "daily_quota_exceeded"` | 100 emails were sent today. Wait until midnight UTC or upgrade |
| `resend answered 422` | Resend refused the address, for example one ending in `example.com` |

| Other problems | Cause and fix |
|---|---|
| The server stops and names a setting | It is missing from `.env`, or `JWT_SECRET` is shorter than 32 characters |
| `429` | Our own limit: one code a minute and 5 an hour for each email. `Retry-After` gives the seconds to wait |
| `500` | Often `goose up` has not been run, or the database can't be reached. The log gives the cause |
| `204`, but no email | Check spam, then [Logs](https://resend.com/logs) in Resend |

## Sources

- [Create an API key](https://resend.com/docs/create-an-api-key)
- [Test sender](https://resend.com/docs/knowledge-base/403-error-resend-dev-domain)
- [Add a domain](https://resend.com/docs/add-a-domain) and [regions](https://resend.com/docs/dashboard/domains/regions)
- [Errors](https://resend.com/docs/api-reference/errors)
- [Sending limits](https://resend.com/docs/knowledge-base/resend-sending-limits)
