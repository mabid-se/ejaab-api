# Cloudflare R2 setup

R2 stores the profile photos, the ID images and the chat images. All are private: only the API can open them.

Never put a real key in this file, in Git or in a chat. Real values go only in `.env`.

*Checked against Cloudflare's documentation on 2026-12-27. Button names may change.*

## 1. Turn on R2

1. Log in to the [Cloudflare dashboard](https://dash.cloudflare.com).
2. Open **Storage & databases > R2 > Overview**.
3. Finish the checkout to add R2 to your account. It may ask for a payment card.

Free each month: 10 GB of storage, 1 million writes and 10 million reads. Above that, Cloudflare charges you.

## 2. Create three buckets

A bucket is like a folder. Do this three times, once for each name: `ejaab-dev-photos`, `ejaab-dev-ids` and `ejaab-dev-chat`.

1. Click **Create bucket** and enter the name.
2. Under **Location**, choose **Specify jurisdiction**, then **European Union**. This can't be changed later.
3. Click **Create bucket**.
4. Don't turn on public access. New buckets are private.

## 3. Create the key

1. On the R2 overview, next to **API Tokens**, click **Manage**.
2. Click **Create Account API token**.
3. Permission: **Object Read & Write**.
4. Choose **Apply to specific buckets only** and select all three buckets.
5. Create it, and keep the page open. The secret is shown only once.

## 4. Fill in `.env`

```
R2_ACCOUNT_ID=<see below>
R2_ACCESS_KEY_ID=<Access Key ID>
R2_SECRET_ACCESS_KEY=<Secret Access Key>
R2_PHOTOS_BUCKET=ejaab-dev-photos
R2_ID_BUCKET=ejaab-dev-ids
R2_CHAT_BUCKET=ejaab-dev-chat
```

The account ID is in the address at the bottom of the key page. It is the part between `https://` and the first dot.

## If you already have the first two buckets

The chat bucket came later, with M6-06:

1. Create `ejaab-dev-chat` as in step 2.
2. On the R2 overview, next to **API Tokens**, click **Manage** and edit your token.
3. Add the new bucket to its list and save. If you can't, make a new key as in step 3.
4. Add `R2_CHAT_BUCKET=ejaab-dev-chat` to `.env` and restart the API.

## 5. Test it

You need an account with a candidate profile. Until the app has the photo screen, use the Swagger page:

1. Run `goose up`, then restart the API with `API_DOCS=true` in `.env`.
2. Open http://localhost:8080/api/docs and log in with an emailed code. Put the access token under **Authorize**.
3. `POST /api/v1/profile/photos`: choose a JPEG photo and send it. The answer is `201` with a link.
4. Open the link in the browser: you see the photo. After 15 minutes the same link must fail.
5. `DELETE /api/v1/profile/photos/{id}` with the photo's ID: the answer is `204`.

The file stays in R2 after step 5. That is normal: M7-10 deletes the files of removed photos later.

Then test the ID bucket. Use a made-up picture, never a real ID:

1. `PUT /api/v1/identity/document` with `{"type":"passport","country":"PK"}`: the answer is `204`.
2. `PUT /api/v1/identity/images/front`: choose a JPEG picture. The answer is `204`.
3. Look in the bucket `ejaab-dev-ids` in Cloudflare: there is one file.
4. Send another picture in the same way: there is still one file, with a new name.

Then test the chat bucket, with two connected test people and the image model running (`docs/DOCKER_SETUP.md`):

1. `GET /api/v1/chats`: copy the chat's ID.
2. `PUT /api/v1/chats/{id}/images/{messageId}`: use a new random UUID as `messageId`, and choose a normal JPEG photo. The answer is `201` with the status `delivered`.
3. Look in the bucket `ejaab-dev-chat` in Cloudflare: there is one file.

## Before launch

Create three new buckets and a new key for real users, such as `ejaab-prod-photos`, `ejaab-prod-ids` and `ejaab-prod-chat`. Never use the `dev` ones for real people.

## Problems

| What you see | Cause and fix |
|---|---|
| `503` when adding a photo, ID image or chat image | A value in `.env` is missing or wrong. Check step 4 and restart the API |
| The log says "access denied" | The key doesn't have all three buckets, or not **Object Read & Write**. Make a new key |
| The log says "no such bucket" | The name is wrong, or the bucket was not created for the European Union. Create it again |

## Sources

- [Get started](https://developers.cloudflare.com/r2/get-started/)
- [EU buckets](https://developers.cloudflare.com/r2/reference/data-location/)
- [Keys](https://developers.cloudflare.com/r2/api/tokens/)
- [Prices](https://developers.cloudflare.com/r2/pricing/)
