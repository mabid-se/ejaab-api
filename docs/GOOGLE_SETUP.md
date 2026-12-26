# Google sign-in setup

This tells Google about our app and gives the API its IDs. The IDs are not secret, but keep `.env` private as always.

*Checked against Google's documentation on 2026-12-27. Button names may change.*

## 1. Create the project

1. Open the [Google Cloud Console](https://console.cloud.google.com).
2. Create a project named `ejaab-dev`.
3. Open [Google Auth Platform](https://console.cloud.google.com/auth/overview) and click **Get started**.
4. App name: `Ejaab`. Support email: yours.
5. Audience: **External**.
6. Add your contact email, then finish.

You don't need to add any extra permissions (scopes).

## 2. Create the web ID

The app names this ID when it asks Google for a proof. You need it even without a website.

1. Open [Clients](https://console.cloud.google.com/auth/clients) and click **Create client**.
2. Type: **Web application**. Name: `ejaab-web`.
3. Leave the addresses empty and click **Create**.
4. Copy the **Client ID**. It ends in `.apps.googleusercontent.com`.
5. Ignore the client secret: we don't use it.

## 3. Create the iOS ID

1. Create another client. Type: **iOS**.
2. Bundle ID: `app.ejaab`.
3. Copy the **Client ID**.

## 4. Create the Android ID

1. Get the SHA-1 fingerprint of the key that signs the app. With Expo, run `eas credentials` in `ejaab-mobile`.
2. Create another client. Type: **Android**.
3. Package name: `app.ejaab`. Paste the SHA-1.
4. You don't need to copy this ID.

Make one Android client for each signing key. Before launch, add one with the SHA-1 that Google Play shows for app signing.

## 5. Fill in `.env`

Put the web ID and the iOS ID on one line, with a comma between them:

```
GOOGLE_CLIENT_IDS=<web ID>,<iOS ID>
```

Then restart the API.

## 6. Give the IDs to the mobile app

`ejaab-mobile` needs the web ID and the iOS ID for its Google button.

## 7. Test it

Do this when the mobile app has its Google button:

1. Log in with a Gmail address that already has an account. You should get into the same account.
2. Log in with a new Gmail address. You should get a new account.

## Problems

| What you see | Cause and fix |
|---|---|
| `503`, and the log says `GOOGLE_CLIENT_IDS is not set` | Do step 5 and restart the API |
| `503`, and the log says `google's keys were not fetched` | The API can't reach Google. Check the internet connection |
| `400` "Google sign-in did not work" | The app uses an ID that is not in `GOOGLE_CLIENT_IDS`, or the proof is over an hour old |
| `409` "Please log in with a code" | Not an error: Google doesn't control this email, or the account uses another Google account |
| `500` | Often `goose up` has not been run |
| Google shows an error inside the app | Often a wrong SHA-1 or package name. A change can take from 5 minutes to a few hours |

## Sources

- [Create clients](https://support.google.com/cloud/answer/15549257)
- [Check a proof on the server](https://developers.google.com/identity/gsi/web/guides/verify-google-id-token)
- [IDs for a React Native app](https://react-native-google-signin.github.io/docs/setting-up/get-config-file)
