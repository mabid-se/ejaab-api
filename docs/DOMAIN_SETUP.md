# Domain and email address setup

`ejaab.app` is the address of the website, the API, the admin dashboard and our emails. Cloudflare manages it.

*Checked against Cloudflare's documentation on 2026-12-28. Button names may change.*

## 1. Get the domain

**If you don't own it yet:**

1. Log in to the [Cloudflare dashboard](https://dash.cloudflare.com) and confirm your email address if it asks.
2. Open **Register domains** and search for `ejaab.app`.
3. Click **Purchase**, choose the number of years and enter your real contact details.
4. Click **Complete purchase**.
5. Open the email that asks you to confirm your address. Without this the domain stops working.

It renews by itself every year. Keep the payment card up to date.

**If you bought it somewhere else:**

1. In Cloudflare, open **Domains** and click **Onboard a domain**.
2. Enter `ejaab.app` and choose the **Free** plan.
3. Cloudflare shows two nameservers. Enter them at the company where you bought the domain, instead of the old ones.
4. Wait until Cloudflare shows the domain as **Active**.

## 2. Receive emails

The stores, Apple and our users need an address at our own domain. Cloudflare can forward its emails to your normal inbox, for free.

1. Open **Compute > Email Service > Email Routing** and click **Onboard Domain**.
2. Choose `ejaab.app` and click **Done**. Cloudflare adds the DNS records itself.
3. Open **Destination Addresses**, enter your normal email address, and click the link in the email you receive.
4. Open **Routing Rules** and click **Create routing rule**. Do this once for each address:

| Email pattern | Used for |
|---|---|
| `support` | Users, and the contact address in the stores |
| `admin` | Your accounts at Apple, Google and Expo |

5. For each one, choose **Send to an email** and your normal address, then **Save**.

This only receives. If you answer from your normal inbox, people see your normal address.

## 3. Test it

1. Send an email to `support@ejaab.app` from **another** account than the one it is forwarded to.
2. It must arrive within a few minutes. Check spam too.

## 4. Send emails from our domain

Now do section 5 of `RESEND_SETUP.md`. Until then, login codes reach only your own address.

Resend's records are for a part of the domain that starts with `send.`, so they don't disturb the records from step 2. Don't delete either of them.

## Later

Don't add these yet. They are made when each project goes live (M8-07 and M8-10):

| Address | Project |
|---|---|
| `ejaab.app` | `ejaab-web` |
| `admin.ejaab.app` | `ejaab-admin` |
| `api.ejaab.app` | `ejaab-api` |

## Problems

| What you see | Cause and fix |
|---|---|
| The domain is not in the search results | Someone owns it. If it is you, use "bought it somewhere else" |
| "Non-Cloudflare MX records exist" | Another email service uses the domain. If you don't need it, delete its MX records and try again |
| The test email doesn't arrive | Check that the destination address is confirmed, and that you sent it from another account |

## Sources

- [Buy a domain](https://developers.cloudflare.com/registrar/get-started/register-domain/)
- [Use a domain from another company](https://developers.cloudflare.com/dns/zone-setups/full-setup/setup/)
- [Forward emails](https://developers.cloudflare.com/email-routing/get-started/enable-email-routing/)
