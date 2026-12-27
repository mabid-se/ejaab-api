# WhatsApp setup

With this, a candidate proves that a phone number is theirs by sending us a WhatsApp message. We only receive messages and never send one, so it is free.

Never put a real secret in this file, in Git or in a chat. Real secrets go only in `.env`.

*Checked against Meta's documentation on 2026-12-27. Button names may change.*

## 1. Get a phone number

- It must be able to receive an SMS or a call.
- It can't be in use in the WhatsApp app. Use a new SIM, or delete its WhatsApp account first.
- Afterwards it doesn't work in the normal WhatsApp app any more.

## 2. Create the app at Meta

1. Log in at [developers.facebook.com/apps](https://developers.facebook.com/apps) and click **Create App**.
2. Choose **Connect with customers through WhatsApp**.
3. Choose your business portfolio, or create one.

## 3. Add the number

1. Open [WhatsApp Manager](https://business.facebook.com/wa/manage/phone-numbers/), add the number, and confirm it with the code you receive.
2. In the app dashboard, open the WhatsApp **API Setup** page. Create an access token, and write down the **Phone number ID** and the **WhatsApp Business Account ID**.
3. Register the number. Meta allows this only with a command. Choose your own 6-digit PIN and keep it safe. Use the newest version that the API Setup page shows, such as `v25.0`. Run both commands in Git Bash:

```
curl -X POST "https://graph.facebook.com/<VERSION>/<PHONE_NUMBER_ID>/register" -H "Authorization: Bearer <TOKEN>" -H "Content-Type: application/json" -d '{"messaging_product":"whatsapp","pin":"<PIN>"}'
```

4. Connect the app to your WhatsApp account:

```
curl -X POST "https://graph.facebook.com/<VERSION>/<WHATSAPP_BUSINESS_ACCOUNT_ID>/subscribed_apps" -H "Authorization: Bearer <TOKEN>"
```

Both must answer `{"success":true}`. The API doesn't need the token, so don't save it.

## 4. Fill in the values

1. In the app dashboard, open **App settings > Basic** and copy the **App secret**.
2. Make up the second secret: `openssl rand -hex 32`
3. Put both in `.env`:

```
WHATSAPP_APP_SECRET=<App secret>
WHATSAPP_VERIFY_TOKEN=<your made-up secret>
```

4. In `internal/config/constants.go`, replace `15555550100` with your number: digits only, with the country code and without `+`.
5. Restart the API.

## 5. Tell Meta where the API is

Meta must reach the API over the internet with `https`. Your own computer needs a tunnel, for example [cloudflared](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/do-more-with-tunnels/trycloudflare/): `cloudflared tunnel --url http://localhost:8080`. It prints an address. Stop it after the test, because until then anyone with the address can reach your API.

1. In the app dashboard, open the WhatsApp **Configuration** page.
2. **Callback URL**: `https://<your address>/api/v1/webhooks/whatsapp`
3. **Verify token**: the same as `WHATSAPP_VERIFY_TOKEN`.
4. Save. If it is refused, the API is not reachable or the token is different.
5. Under the fields, subscribe to **messages**.
6. Fill in what Meta asks for under **App settings > Basic**, then switch the app to **Live**. Otherwise some messages may not arrive.

## 6. Test it

Run `goose up` first. Then use the Swagger page, logged in as a candidate:

1. `PUT /api/v1/profile/phone` with the number of your own WhatsApp.
2. `POST /api/v1/profile/phone/verification`: open the link on your phone and send the message.
3. `GET /api/v1/profile/privacy`: `verified` must be `true`.

## Before launch

Set the Callback URL to the address of the live server.

## Problems

| What you see | Cause and fix |
|---|---|
| `503` when starting | A secret is missing, or the number is still `15555550100`. Do step 4 again |
| Nothing arrives at the API | Check step 3 (second command) and step 5 (**messages** and **Live**) |
| The API log shows `403` for the WhatsApp address | `WHATSAPP_APP_SECRET` is wrong |
| `200`, but not verified | The message came from another number, was changed, or is older than 30 minutes. Get a new link |
| The log says "without a phone number" | WhatsApp hid the sender's number. Tell Claude if it happens often |

## Sources

- [Phone numbers](https://developers.facebook.com/documentation/business-messaging/whatsapp/business-phone-numbers/phone-numbers) and [registration](https://developers.facebook.com/documentation/business-messaging/whatsapp/business-phone-numbers/registration)
- [Webhook endpoint](https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/create-webhook-endpoint) and [connecting the app](https://developers.facebook.com/documentation/business-messaging/whatsapp/solution-providers/manage-webhooks/)
- [App secret and Live mode](https://developers.facebook.com/docs/development/create-an-app/app-dashboard/basic-settings)
- [WhatsApp links](https://faq.whatsapp.com/5913398998672934)
