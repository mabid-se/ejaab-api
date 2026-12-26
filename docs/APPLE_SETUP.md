# Apple sign-in setup

This tells Apple about our app and gives the API its ID. The ID is not secret, but keep `.env` private as always.

You need a paid [Apple Developer Program](https://developer.apple.com/programs/) membership, as the Account Holder or an Admin.

*Checked against Apple's documentation on 2026-12-27. Button names may change.*

## 1. Register the app

1. Open [Identifiers](https://developer.apple.com/account/resources/identifiers/list).
2. If `app.ejaab` is already in the list, go to section 2.
3. Click **+**, choose **App IDs**, then **App**.
4. Description: `Ejaab`. Bundle ID: **Explicit**, `app.ejaab`.
5. Tick **Sign in with Apple**.
6. Click **Continue**, then **Register**. Go to section 3.

## 2. If the app is already registered

1. Open `app.ejaab` in the list.
2. Tick **Sign in with Apple** and click **Save**.
3. Make a new iOS build: the old provisioning profile no longer works.

You don't need a Services ID or a key for this.

## 3. Let our emails reach hidden addresses

People can choose "Hide My Email". Apple then gives us a private address, and **returns our emails unless our sender is registered**.

1. Open [Services](https://developer.apple.com/account/resources/services/list).
2. Under **Sign in with Apple for Email Communication**, click **Configure**.
3. Click **+** next to **Email Sources**.
4. Enter the domain of `EMAIL_FROM`, and the `send.` domain that Resend shows for it, with a comma between them.
5. Click **Next**, then **Register**.
6. Check that the list shows that the SPF check passed.

This needs our own domain in Resend (see `RESEND_SETUP.md`). It does not work with `onboarding@resend.dev`.

## 4. Fill in `.env`

```
APPLE_CLIENT_IDS=app.ejaab
```

Then restart the API.

## 5. Test it

Do this on an iPhone, when the mobile app has its Apple button:

1. Log in with Apple and share an email that already has an account. You should get into the same account.
2. In the iPhone's settings, open your name, then **Sign in with Apple**, and stop using it for Ejaab. Log in again: you should still get into the same account.
3. With another Apple account, choose **Hide My Email**. You should get a new account.

## Problems

| What you see | Cause and fix |
|---|---|
| `503`, and the log says `APPLE_CLIENT_IDS is not set` | Do section 4 and restart the API |
| `503`, and the log says `Apple's keys were not fetched` | The API can't reach Apple. Check the internet connection |
| `400` "Apple sign-in did not work" | The app's bundle ID is not in `APPLE_CLIENT_IDS`, or the proof is too old. In Expo Go the bundle ID is not ours: use a development build |
| `409` "Please log in with a code" | Not an error: Apple sent no verified email, or the account uses another Apple account |
| `500` | Often `goose up` has not been run |
| Emails to a hidden address don't arrive | Do section 3 |

## Sources

- [Register an App ID](https://developer.apple.com/help/account/identifiers/register-an-app-id/)
- [Turn on Sign in with Apple](https://developer.apple.com/help/account/identifiers/enable-app-capabilities)
- [Send email to hidden addresses](https://developer.apple.com/help/account/capabilities/configure-private-email-relay-service/)
- [Check a proof on the server](https://developer.apple.com/documentation/signinwithapple/verifying-a-user)
