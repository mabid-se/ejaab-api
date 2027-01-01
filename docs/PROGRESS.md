# Progress: ejaab-api

Update this file at the end of every slice.

## Done

- **Starter (M0):** `GET /health` with a test, `openapi.yaml`, `settings` migration (run on `ejaab-dev`), GitHub tests. The Docker files were first tested in M3-06.
- **M1-03:** Error format, request log, crash handling, `GET /health/ready`, and sqlc with the first database connection.
- **M1-17:** Settings store. `settings.OpenMarkets` reads the open markets from the database (Pakistan only at first).
- **M1-06:** Sign-up and login with an emailed code, with limits. Tested with a real email on `ejaab-dev` (2026-12-26).
- **M1-13:** Admin login with an emailed code, then an authenticator app. Tested with a real email and authenticator app on `ejaab-dev` (2026-12-26).
- **M1-09:** Refresh, app logout, admin logout, and `auth.ForUser`, the check that protects endpoints for logged-in users. Tested with a real email on `ejaab-dev` (2026-12-26).
- **M1-05:** Swagger page at `/api/docs`, only when `API_DOCS=true`. Tested in Chrome (2026-12-26).
- **M1-10:** Account types. A logged-in user chooses candidate or representative, and the app can read it. Tested with a real email on `ejaab-dev` (2026-12-26).
- **M1-11:** Gender and date of birth for candidates, with the 18+ block. Tested by the owner on `ejaab-dev` (2026-12-26).
- **M1-12:** Country of residence. Only open countries are accepted (Pakistan only at first). Tested by the owner on `ejaab-dev` (2026-12-26).
- **M1-14:** Admin roles. Six roles with a fixed permission table, the check that protects admin endpoints, and `GET /api/v1/admin/me`. Not yet tried on `ejaab-dev`.
- **M1-16:** Admin users. A Super Admin lists, adds and removes admins and changes their roles. Not yet tried on `ejaab-dev`.
- **M1-15:** Audit log. Admin logins and changes to admins are recorded, and Super Admins and Admins can search the record. Not yet tried on `ejaab-dev`.
- **M1-18:** Settings screen (the API part). Super Admins and Admins see and change the open markets, and each change is in the audit log. Not yet tried on `ejaab-dev`.
- **M1-07:** Google sign-in. A person signs up or logs in with Google, and gets into the account they already have with the same email. Not yet tried with a real Google login.
- **M1-08:** Apple sign-in. It works like Google sign-in, also with "Hide My Email". Not yet tried with a real Apple login.
- **M1-20:** Analytics consent. A user allows or refuses the recording of how they use the app, and can change the answer at any time. Not yet tried on `ejaab-dev`.
- **M1-19:** Event recording. What users (who agreed) and website visitors do is saved with device and approximate location, and every sign-up and login is always saved. Not yet tried on `ejaab-dev`.
- **M2-16:** Option lists. Users read the lists (education, fields of study, professions, languages, cities), which start with about 500 options. Super Admins and Admins add, rename, move, hide and show options, and each change is in the audit log. Not yet tried on `ejaab-dev`.
- **M2-01:** Basic profile fields. A candidate saves their name, nationalities, origin, country and city, and reads their profile with their age and what is still missing. Not yet tried on `ejaab-dev`.
- **M2-02:** Education and profession. A candidate chooses their education, field of study and profession from the lists, and can add a job title. A job title with contact details is refused. Not yet tried on `ejaab-dev`.
- **M2-03:** Languages and height. A candidate saves up to 10 languages, each with a level, and their height in centimetres. Not yet tried on `ejaab-dev`.
- **M2-04:** Free-text sections. A candidate writes "About me", "About my family" and "What I'm looking for", up to 1,000 characters each. A text with contact details is refused. Not yet tried on `ejaab-dev`.
- **M2-05:** Religious practice. A candidate saves their practice, prayer, hijab or beard, halal diet, sect, movement and madhhab. Only sect is needed to go live. A corrected gender empties the hijab or beard answer. Not yet tried on `ejaab-dev`.
- **M2-06:** Marital status and children. A candidate saves their marital status, whether they have children who live with them, and what they want in future. Marital status is needed to go live. "Married" and "separated" are refused. Not yet tried on `ejaab-dev`.
- **M2-07:** Family and relocation. A candidate saves how their family is involved, where the couple would live, and who could move, with up to 20 countries. All are optional. Not yet tried on `ejaab-dev`.
- **M2-08:** Career and lifestyle. A candidate saves their career plan, what they expect of their partner's career, when they want to marry, whether they are a revert, and smoking. All are optional, and men and women get the same questions. Not yet tried on `ejaab-dev`.
- **M2-09:** Partner preferences. A candidate says what they look for in 27 fields, each Mandatory or Preferred, and can remove it again. Marriage timeline, family role, movement and madhhab can only be Preferred. Seven fields first need the candidate's own answer. Not yet tried on `ejaab-dev`.
- **M2-10:** "Prefer not to say" warning. The apps show the text from `openapi.yaml`, so the API needed no code.
- **M2-12:** Mandatory limit. A preference without a level is Preferred, and a candidate can have at most 5 Mandatory ones. Super Admins and Admins can change the 5 to any number from 1 to 20, and each change is in the audit log. Not yet tried on `ejaab-dev`.
- **M2-11:** Who can invite. A candidate chooses who may send them invitations: anyone verified, or only people who meet their Mandatory preferences (the default). M5 will use the setting. Not yet tried on `ejaab-dev`.
- **M2-13:** Photo upload. A candidate adds up to 16 photos, puts them in order and removes them. They are private in Cloudflare R2, without the place and time that a phone saves in them, and each link works for 15 minutes. A photo is now needed to go live. Admins can change the 16 to any number from 1 to 20. Not yet tried with the real R2.
- **M2-14:** Photo privacy. A candidate chooses who sees the album (verified users at first, accepted connections or only me), can choose a stricter level for one photo, and can blur the photos until they accept someone. A photo is never more open than the album. M4 will use the settings. Not yet tried on `ejaab-dev`.
- **M2-15:** Field visibility. A candidate chooses who sees each of 29 answers, can hide their surname until they accept someone, and can add a phone number as Private or Open, or remove it. The app must ask for that choice, because there is no default. M4 and M5 will use the settings. Not yet tried on `ejaab-dev`.
- **M2-25:** WhatsApp phone verification. A candidate gets a link that opens WhatsApp with a ready message to us. When it arrives from their number within 30 minutes, the number is verified. Another number is not verified again. It is off until the owner sets it up. Not yet tried with the real WhatsApp.
- **M2-17:** Representative draft. A representative saves their own name and makes a draft profile for one candidate, fills in every section, corrects mistakes and can cancel it. They never see or change the privacy settings or the phone number. After the candidate joins (M2-19), only the candidate can correct or delete it. Not yet tried on `ejaab-dev`.
- **M2-18:** ID and selfie. A candidate chooses an ID document and sends its front and back, and a selfie. No user endpoint ever shows them again, and a new image deletes the old file for good. A representative can send the document but never the selfie. Not yet tried with the real R2.
- **M2-19:** Candidate consent link. A representative gets a one-time link for the candidate, to share or have emailed, at most 5 a day. The candidate sees who made the profile and refuses without an account, or logs in and agrees: the profile is then theirs, and we keep a record of what they agreed to. The app sees whether consent and selfie are done. Not yet tried on `ejaab-dev`.
- **M2-20:** Representative roles. A candidate sees their representatives and makes each one a Full manager, Assistant or Wali. They can adjust what a Full manager or Assistant may do. Every profile, preference, photo and ID endpoint checks it, and a change counts at once. Browsing, invitations and chat will use their permissions in M4, M5 and M6. Not yet tried on `ejaab-dev`.
- **M2-23:** Push notifications. The app registers a phone after each login, and logging out ends its notifications. The API can send four general texts, without names, through Expo, or by email if the user has no phone. M2-21 sends the first ones. Not yet tried with a real phone.
- **M2-21:** Manage representatives. A candidate invites up to 3 representatives with a one-time link, confirms each one with one tap, and removes them at once. The candidate and their representatives see who changed what, and the candidate is notified of a representative's changes, at most once an hour. Not yet tried on `ejaab-dev`.
- **M2-24:** Job runner. The server can run jobs at set times. A failed job is tried again after 5 and 15 minutes, and after the third failure the Super Admins get an email, at most once a day. Two servers never run the same job together. M2-22 adds the first job.
- **M2-22:** Consent reminder. Every day at 10:00 in Pakistan, a representative is reminded once if the candidate has not agreed, or has not taken the selfie, 14 days after the link was made. Admins can change the 14 to any number from 1 to 90. Not yet tried on `ejaab-dev`.
- **M3-01:** Submit for verification. A finished profile is sent with one tap, which starts the identity check and the profile review. Everything that is missing is named. While the identity is checked, the name, gender, date of birth, document and images can't change. The app can read both statuses. Not yet tried on `ejaab-dev`.
- **M3-02:** Verification queue. A Verification Officer, Admin or Super Admin sees who waits, the longest first, opens the ID, selfie and details, and approves or rejects with a reason. After three of the reasons the person can't send it again. The same ID can't be used by two candidates, and its number is saved only as a fingerprint. Every view and decision is in the audit log. Not yet tried on `ejaab-dev`.
- **M3-03:** Verification status. The app shows whether the identity was rejected and why, and the candidate can correct it and send it again, except after a final reason. The candidate is notified that there is news, but not what was decided. Not yet tried on `ejaab-dev`.
- **M3-04:** Profile approval queue. A Moderator, Senior Moderator, Admin or Super Admin sees which profiles wait, the oldest first, and only after the identity is verified. They open the photos, the selfie and every answer, but never the ID, date of birth or phone number. Demands about caste or complexion are pointed out, also in Urdu. Every view is in the audit log. Not yet tried on `ejaab-dev`.
- **M3-05:** Approve or reject a profile. A moderator approves a profile, or rejects it with reasons and a note that the candidate sees, corrects and sends again. A profile is discoverable only when the identity is verified and the profile approved. An approved profile can't lose its main photo, marital status or sect. Every decision is in the audit log. Not yet tried on `ejaab-dev`.
- **M3-08:** Representative ID verification. A representative sends their own ID and selfie, apart from the candidate's, and sees the status and the reason. The check is in the same queue, marked as `representative`, and shows nothing of the candidate. One person can use the same ID as a representative and as a candidate, but two representatives can't share one. Not yet tried on `ejaab-dev`.
- **M3-12:** Unverified user limits. One check lets only verified users through, and for a representative the candidate must be verified too. M5 and M6 put it in front of invitations, messages and images. The app sees in the account who still has to verify. Not yet tried on `ejaab-dev`.
- **M3-10 and M3-09:** Pending changes, with a warning first. A verified person who changes their name, gender or date of birth is asked to confirm it. The old one stays live until an officer approves the new one, who sees both. The person can correct or cancel the change until it is sent. A new main photo of a live profile waits for a moderator, who compares it with the selfie. Not yet tried on `ejaab-dev`.
- **M3-11:** Document expiry. A person is reminded once, 30 days before their ID document expires (a setting), and can then send a new one. When it expires, their status becomes `expired` and the profile is hidden, unless a new document already waits for an officer. After the approval the profile is back without a new review. The same counts for representatives. Not yet tried on `ejaab-dev`.
- **M3-13:** Admin home page. An admin sees how many identity checks, new profiles and edits of live profiles wait, but only for the queues that their role may open. The numbers are the same as in the queues. Not yet tried on `ejaab-dev`.
- **M3-14:** User lookup. Every admin finds users by part of a name or email, or by a whole ID, and opens their basic information: statuses, age, city, and who manages the profile. There is no ID, photo, text, phone number or date of birth. Deleted accounts are found too. Every opened user is in the audit log, a search is not. Not yet tried on `ejaab-dev`.
- **M4-01:** Search. A verified user searches people of the other gender with 18 filters and gets pages of 20 cards, the newest profile first. A card shows only what the person lets verified users see, and whoever hides or did not answer a filtered question is not found. A representative needs the permission to browse. Not yet tried on `ejaab-dev`.
- **M4-02:** Search exclusion rules. Search leaves out people because of a block, a hide, a rejection, an ended connection or "Not interested", and profiles that are hidden or found their match. Nothing shows that someone is missing. The rule is in one view, `exclusions`, for the rest of M4. The buttons come in M4-12 and M5, so there is nothing to try yet.
- **M4-03:** Blurred cards. Unverified users can search now, but a card has only the age, city and profession, and they can only filter on age, country, city and profession. A representative gets normal cards only when both are verified. Every new photo gets a tiny blurred copy, and whoever turned blur on shows only that copy. Not yet tried on `ejaab-dev`.
- **M4-04:** Opening a profile, and "Selected users". A verified user opens the profile of someone else and gets only the answers and photos that this person allows. A hidden answer looks like an empty one, and everybody who is not available gives the same answer. A candidate can choose the new level "Selected users" for each answer, photo and the album, and keeps one list of at most 100 people for it. Not yet tried on `ejaab-dev`.
- **M4-06:** Compatibility rules. One function compares a preference with another person and says Compatible, Worth discussing or Conflict, for all 27 fields. No answer is a Conflict. M4-05 uses it, so there is nothing to try yet.
- **M4-05:** Mutual Mandatory check. One function says whether two people pass each other's Mandatory preferences, and if not, whose preference and which field. Only a Conflict fails, and no answer is a Conflict. The recommendations (M4-11 and M4-12) are the first to use it, so there is nothing to try yet.
- **M4-07:** Match score and minimum. One function gives the share of the viewer's Preferred items that match, where "Worth discussing" counts half, and says if it reaches a minimum. The score is never shown, stored or logged. Admins can change the minimum, `min_match_score`, 40 at first (0 to 100). M4-11 is the first to use both. Not yet tried on `ejaab-dev`.
- **M4-08:** Effect of a Mandatory preference. Before a user makes a preference Mandatory, the app can ask how many profiles it hides: `few`, `some`, `most`, or `unknown` with fewer than 20 people to compare. It also says when Preferred is better, because fewer than 10 would remain. It never gives a number and saves nothing. Not yet tried on `ejaab-dev`.
- **M4-09 and M4-10:** Match explanations. One function says in ready sentences what fits, what is worth discussing and what differs, and ends with one friendly sentence. It never mentions a hidden or missing answer, a score, or the other person's Mandatory preferences. M4-12 is the first to show it, so there is nothing to try in the app yet.
- **M4-11:** Daily recommendations. Every night at 03:00 in Pakistan, everyone who can be found gets up to 10 people who fit them. Both pass each other's Mandatory preferences, and the score reaches the minimum. People they were never shown come first, then those shown longest ago. Admins can change the number, `daily_recommendations` (1 to 20). M4-12 is the first to show the sets. Not yet tried on `ejaab-dev`.
- **M4-12:** Recommendations and "Not interested". A verified user opens the set of today, each card with its explanation. If there is no set yet, it is made at that moment. Whoever no longer fits or is no longer available is gone at once. The candidate, or a representative who may shortlist, marks someone as "Not interested". That person leaves the search and the recommendations, is not told, and comes back when it is undone. Not yet tried on `ejaab-dev`.
- **M4-13:** Close matches. A separate list shows people who miss exactly one of the user's own Mandatory preferences and pass everything else. The card says which one, but only if the user may see that answer. The list is made every night together with the recommendations, with the same limit. Not yet tried on `ejaab-dev`.
- **M4-14:** Shortlist. The candidate and the representatives save people in one shared list, which shows who added each one. A Wali, or a representative without the permission "shortlist", can't change it. Whoever is not available is left out until they are back. The last choice between the shortlist and "Not interested" counts. Every normal card and profile says whether the person is in the list. Not yet tried on `ejaab-dev`.
- **M5-01:** Send an invitation. A verified candidate with a live profile, or a representative who may send invitations, invites someone, if that person's "Who can send me invitations" allows it. The refusal never says why. Both sides have a list, which shows the representative who sent it. Only one invitation can be pending between two people. Cards and profiles say what there is between the two, and whoever is invited leaves the recommendations. Not yet tried on `ejaab-dev`.
- **M5-02:** Daily invitation limits. A candidate and the representatives together send at most 30 invitations a day, and the count starts again at midnight in Pakistan. Withdrawn ones count too. The sent list says how many are left today. Admins can change the number, `daily_invitations` (1 to 100). Not yet tried on `ejaab-dev`.
- **M5-03:** Invitation note. The sender can add a note of up to 300 characters, and both sides read it in their lists. A note with contact details, or a demand about caste or complexion, is refused at once, also in Urdu, and nothing is sent. Not yet tried on `ejaab-dev`.
- **M5-11:** Invitation history. The candidate and the representatives who may send invitations see who sent, received, answered or ended what, 50 to a page. Nobody reads there that they were rejected, blocked or hidden from, and only the candidate sees whom they blocked or hid from. Later slices only add their events. Not yet tried on `ejaab-dev`.
- **M5-04:** Accept, reject, withdraw. Only the candidate accepts or rejects, and the sender's side can withdraw. Accepting connects the two at once: each sees the surname, clear photos and answers that the other shows to accepted connections. Invitations and profiles say if a wali or another representative reads the chats. The same person can be invited twice in 30 days. Not yet tried on `ejaab-dev`.
- **M5-05:** Effects of a rejection. Whoever is rejected no longer finds the person who rejected them, and everything looks exactly as if that person hid their profile. The one who rejected still finds the other and can invite them later, which undoes the rejection. Inviting or accepting someone also undoes "Not interested". Not yet tried on `ejaab-dev`.
- **M5-08:** End, block, hide. Only the candidate can do it, also when not verified, and the other person is never told. After ending a connection or hiding, the other one no longer finds the candidate. A block works both ways. Both also answer a pending invitation, and a block ends the connection. Two lists show who is blocked or hidden from, to undo it. Not yet tried on `ejaab-dev`.
- **M5-09:** Hide my profile. Only the candidate can hide the profile from everyone new, and show it again without a new review. People they are connected with still open it. While hidden, they can still search and accept invitations, but not send any, and the ones they sent are not shown. Not yet tried on `ejaab-dev`.
- **M5-10:** Found my match. The candidate says that they found their match, and their profile is hidden. All pending invitations close, in both directions, and the other side reads "This candidate is no longer looking", without a name. Connections stay. The candidate can say that they met on Ejaab and agree to be contacted about their story, and take that back. Showing or hiding the profile ends the match and the consent. Not yet tried on `ejaab-dev`.
- **M5-12:** Phone number visibility. A profile shows the phone number, and if it was verified. Connected people always see it. An Open number is also for verified users who pass "Who can send me invitations". For everyone else it looks like there is no number, and cards never have one. Not yet tried on `ejaab-dev`.
- **M5-06:** Invitation reminders. Whoever has not answered an invitation is reminded after 7 and after 30 days, at 10:00 in Pakistan, without a name and at most once a day. Nobody is reminded about someone who is not available to them now. Admins can change both periods, `invitation_reminder_days` and `invitation_second_reminder_days` (1 to 90). Not yet tried on `ejaab-dev`.
- **M5-07:** Expiry and second invitation. An invitation without an answer expires after 90 days. Nobody is told: it leaves the received list, and the sent list says `expired`. The sender can try once more. If that one expires too, they no longer find that person, exactly as after a rejection, until that person invites them. Admins can change the period, `invitation_expiry_days` (1 to 365). Not yet tried on `ejaab-dev`.
- **M6-01:** Real-time text chat. Two connected candidates have one chat, also before the first message, and a message of up to 2,000 characters arrives at once on every phone. Nothing is saved twice or lost when the network fails. After the connection ends, or after a block, both can still read but not write, and connecting again opens the same chat. Whoever is not verified only reads. Not yet tried on `ejaab-dev`.
- **M6-04:** Sender labels. A representative with the permission reads the candidate's chats, also the earlier messages, and writes in them under their own name. Everyone sees on the message who wrote it and how they are related, and the other side sees only the first name. Each chat says which kinds of people read along on the other side. The representative and the candidate must both be verified, and a removed one gets nothing more, at once. Not yet tried on `ejaab-dev`.
- **M6-02:** Read receipts. The sender sees when a message was delivered to the other candidate's phone and when they read it, at once if online. A representative or wali who reads it doesn't count. Whoever switches read receipts off no longer shows or sees "read", also for older messages, but "delivered" stays. Each account has its own unread number, the same on all its phones. Not yet tried on `ejaab-dev`.
- **M6-03:** Typing and online status. Connected people see in the chat when the other candidate is online, was last seen or is typing, and the typing of a representative shows their name. One switch hides all three, at once, and whoever uses it still sees the others. Nobody else ever sees it, and nothing more after the connection ends. Not yet tried on `ejaab-dev`.
- **M6-05:** Text checks and limits. A message with a link is refused, and the sender is told why. Phone numbers, emails and user names are allowed. Each person can send 30 messages a minute and 1,000 in 24 hours, in all chats together, and a representative has their own limit. Not yet tried on `ejaab-dev`.
- **M6-11:** Full push notifications. Whoever has the app closed hears about a new message, once for each chat until they open it or 24 hours pass. A representative who may write gets it too, a wali doesn't. Without a phone it is an email. Each user can switch messages, invitations and reminders off. News about verification, the profile, the ID document and representatives always arrives. Not yet tried on `ejaab-dev`.
- **M6-07:** Edit messages. Whoever sent a message can correct it for 3 hours, or for 15 minutes after the other candidate opened it. While one of the two has read receipts off, it is always 15 minutes after sending. Everyone in the chat sees the new text with "Edited", at once if online. All earlier texts are kept for reports. An edit notifies nobody, and counts as a message for the limits. Not yet tried on `ejaab-dev`.
- **M6-08:** Archive conversation. Everyone in a chat can put it away in their own inbox, also when it has ended, and take it out again. Nobody else notices. A new message, from either side, brings it back for everyone in the chat. Not yet tried on `ejaab-dev`.
- **M6-09:** Wali chat view. A verified wali reads all the candidate's chats, also live, and can't write, edit or show typing. Nobody sees that he read a message or is online. The other side sees in the chat at once when a wali or another reader is added or removed, also in an ended chat, without a notification. Not yet tried on `ejaab-dev`.
- **M6-10:** Chat profile states. A chat goes on when someone hides the profile or found a match. While the other person's ID is expired or their profile is not approved, the chat is paused: it can be read, but not written in, and it goes on by itself afterwards. When the other person is deleted, it is closed and shows "Deleted member". Online, last seen and typing show only in an open chat. Not yet tried on `ejaab-dev`.
- **M3-06:** Image model container. Our own server can say how explicit a picture is, from 0 to 1, without internet, so no picture leaves it. If the model is off, slow or strange, the API gets an error within 10 seconds and never "clean". Nothing uses the answer yet: M6-06 and M3-07 will. Tried in Docker on the owner's computer with drawn pictures and one normal photo (2027-01-02).
- **M6-06:** Chat images. Connected people send images, and our own image model checks each one first. A normal one arrives at once, an explicit one never does, and the rest waits for a moderator, who sees only the image. The sender sees "being checked" or that it was not delivered, and the other side notices nothing. An approved image arrives as a new message at that moment. Each person can send 30 images in 24 hours. Not yet tried with the real R2.

## Next

M1 is merged (2026-12-27), and all its new migrations have run on `ejaab-dev`.

**The first ten slices of M6 are merged (2027-01-01). The last three, from M3-06 on, are for a second pull request.** The owner approved all 11 specs on 2027-01-01, and the endpoints are in `openapi.yaml`. Build one slice per session, each on a branch started from the one before. M3-06 started from `Docs-Docker-Notes`, which is `main` plus the notes about Docker (owner, 2027-01-02).

1. M6-01 ✅ Real-time text chat
2. M6-04 ✅ Sender labels
3. M6-02 ✅ Read receipts
4. M6-03 ✅ Typing and online status
5. M6-05 ✅ Text checks and limits
6. M6-11 ✅ Full push notifications
7. M6-07 ✅ Edit messages
8. M6-08 ✅ Archive conversation
9. M6-09 ✅ Wali chat view
10. M6-10 ✅ Chat profile states
11. M3-06 ✅ Image model container
12. M6-06 ✅ Chat images
13. M3-07 Automatic edit checks

M3-06 and M3-07 are part of this run (owner, 2027-01-01). M3-07 must also keep photos that wait for a moderator out of the cards and profiles of M4.

No slice here waits for another project. `ejaab-mobile` waits for the same slice here, except M3-06. `ejaab-admin` waits for M6-06 and M3-07.

## Owner steps of M6

Each slice adds its steps here. Steps 1 to 4 are for the last three slices. Step 5 is for the ten that are merged. Their migrations 00064 to 00070 have run on `ejaab-dev`, and their decisions are DEC-203 to DEC-209 in `ejaab-requirements`.

1. M3-06: Docker is installed, with its storage on `D:` (done 2027-01-02). The API and the model both started with the real `.env` (owner, 2027-01-02). Left: add `IMAGE_MODEL_URL=http://localhost:8000` to `.env`, for `go run .`.
2. M6-06: create the private EU bucket `ejaab-dev-chat`, give the key access to it, and add `R2_CHAT_BUCKET=ejaab-dev-chat` to `.env`. The steps are in `docs/R2_SETUP.md`, under "If you already have the first two buckets".
3. M6-06: run `goose up` once, after the last slice. Migration 00071 adds the table `chat_images` and lets a message be without a text, so no data can be lost.
4. M6-06: try step 66 under "Test with the apps".
5. M6-01 to M6-05 and M6-07 to M6-11: try steps 56 to 65 under "Test with the apps".

## M5: built and merged

M5 is merged (2027-01-01). Its owner steps are below. The owner approved all 12 specs on 2026-12-31, and the endpoints are in `openapi.yaml`. Build one slice per session, each on a branch started from the one before. The first starts from `M5-Specs`.

1. M5-01 ✅ Send an invitation
2. M5-02 ✅ Daily invitation limits
3. M5-03 ✅ Invitation note
4. M5-11 ✅ Invitation history
5. M5-04 ✅ Accept, reject, withdraw
6. M5-05 ✅ Effects of a rejection
7. M5-08 ✅ End, block, hide
8. M5-09 ✅ Hide my profile
9. M5-10 ✅ Found my match
10. M5-12 ✅ Phone number visibility
11. M5-06 ✅ Invitation reminders
12. M5-07 ✅ Expiry and second invitation

No slice here waits for another project. `ejaab-mobile` waits for the same slice here, except M5-06 and M5-07, which have no screen of their own. The four new settings (M5-02, M5-06, M5-07) appear in `ejaab-admin` by themselves.

**For the slices after M5-11:** whoever changes the status of an invitation also adds a row to `invitation_events` in the same transaction, with the old and new status and the account, empty for the system. Whoever undoes a block or a hide fills `undone_account_id`. The history then shows it by itself.

## Owner steps of M5

Each slice adds its steps here.

1. Every slice: run `goose up` once, after the last slice. It adds four tables (`invitations`, with the note, `invitation_events`, `connections` and `found_matches`), one empty column (`undone_account_id`), two columns with the times of the reminders, and four settings (`daily_invitations`, `invitation_reminder_days`, `invitation_second_reminder_days` and `invitation_expiry_days`), changes who can open a hidden profile, and lets the system hide a person after two expired invitations, so no data can be lost.
2. M5-01 to M5-12: try steps 44 to 55 under "Test with the apps".

## M4: built and merged

M4 is merged (2026-12-31). Its slices, in build order:

1. M4-01 ✅ Search with filters
2. M4-02 ✅ Search exclusion rules
3. M4-03 ✅ Blurred cards
4. M4-04 ✅ Profile view visibility, with "Selected users"
5. M4-06 ✅ Compatibility rules
6. M4-05 ✅ Mutual Mandatory check
7. M4-07 ✅ Match score and minimum
8. M4-08 ✅ Mandatory effect preview
9. M4-09 ✅ Match explanations, with M4-10 ✅ Explanation privacy check
10. M4-11 ✅ Daily recommendation job
11. M4-12 ✅ Recommendations and "Not interested"
12. M4-13 ✅ Close matches
13. M4-14 ✅ Shortlist

No slice here waits for another project. `ejaab-mobile` waits for M4-01 to M4-04, M4-08 and M4-12 to M4-14. The two new settings (M4-07, M4-11) appear in `ejaab-admin` by themselves.

## Owner steps of M4

M4 is merged. Do these if they are not done yet.

1. Every slice: run `goose up` once, now that the last slice is done. It adds four tables (`relationship_events`, `selected_users`, `recommendations`, `shortlist`), two settings and new columns with a default, so no data can be lost.
2. M4-03: upload the old test photos again. They have no blurred copy, so others don't see them while blur is on.
3. M4-09: read all the sentences of the explanations: run `go test -v -run TestEverySentence ./internal/matching`. To change one, tell the agent the new words.

## M3 and the postponed slices

**Postponed (owner, 2026-12-30):** M3-06 and M3-07, because Docker is not installed yet. M4 doesn't need them. They must be done before real users join: until then, photos and texts that are changed after the approval go live without a check.

**M3, all but M3-06 and M3-07 are merged.** The owner approved all 14 specs on 2026-12-29, and the endpoints are in `openapi.yaml`. Build one slice per session, each on a branch started from the one before. The first starts from `M3-Specs`.

1. M3-01 ✅ Submit for verification
2. M3-02 ✅ Verification queue
3. M3-03 ✅ Verification status
4. M3-04 ✅ Profile approval queue
5. M3-05 ✅ Approve or reject profile
6. M3-08 ✅ Representative ID verification
7. M3-12 ✅ Unverified user limits
8. M3-10 ✅ Pending profile changes, with M3-09 Re-verification warning
9. M3-11 ✅ Document expiry
10. M3-13 ✅ Admin home page
11. M3-14 ✅ User lookup
12. M3-06 ✅ Image model container
13. M3-07 Automatic edit checks

The owner decided on 2026-12-29 to merge the first 12 slices from `M3-14-UserLookup` now. M3-06 and M3-07 follow in a second pull request. Since 2027-01-01 they are at the end of the M6 run, see "Next".

No slice here waits for another project. The apps wait for these slices:

| Slice here | `ejaab-mobile` | `ejaab-admin` |
| --- | --- | --- |
| M3-01, M3-03, M3-12 | the same slice | |
| M3-02, M3-04, M3-05, M3-13, M3-14 | | the same slice |
| M3-08, M3-10, M3-07 | the same slice | the same slice |
| M3-09, M3-11 | the same slice | |
| M3-06 | | |

## Owner steps before merging M3

Each slice adds its steps here.

1. Before M3-06: install Docker with `docs/DOCKER_SETUP.md` (done 2027-01-02).
2. M3-02: add the secret `ID_FINGERPRINT_KEY` to `.env`. Until then nobody can be approved, and everything else works.
   - Run `openssl rand -hex 32`.
   - Add the line `ID_FINGERPRINT_KEY=` with the result to `.env`.
   - Save a copy in your password manager. It must never change afterwards.
3. M3-06: add `IMAGE_MODEL_URL` to `.env`. The slice adds it to `.env.example`. Without it, new photos on live profiles wait for a moderator.
4. Every slice: run `goose up` once, after the last slice. M3-01 only adds two new tables and two new columns with a start value, M3-02 only new, empty columns, M3-03, M3-04, M3-12, M3-13 and M3-14 nothing, M3-05 only new, empty columns and a view (a saved query), M3-08 only new columns and wider rules for two tables, M3-10 only a new table, a new, empty column and a wider rule, and M3-11 only a setting, two new, empty columns and a view, so no data can be lost.

## M2: built and merged

Its slices, in build order:

1. M2-16 ✅ Option lists
2. M2-01 ✅ Basic profile fields
3. M2-02 ✅ Education and profession
4. M2-03 ✅ Languages and height
5. M2-04 ✅ Free-text sections
6. M2-05 ✅ Religious practice
7. M2-06 ✅ Marital status and children
8. M2-07 ✅ Family and relocation
9. M2-08 ✅ Career and lifestyle
10. M2-09 ✅ Partner preferences, with M2-10 ✅ "Prefer not to say" warning
11. M2-12 ✅ Mandatory limit
12. M2-11 ✅ Who can invite
13. M2-13 ✅ Photo upload
14. M2-14 ✅ Photo privacy
15. M2-15 ✅ Field visibility
16. M2-25 ✅ WhatsApp phone verification
17. M2-17 ✅ Representative draft
18. M2-18 ✅ ID and selfie
19. M2-19 ✅ Candidate consent link
20. M2-20 ✅ Representative roles
21. M2-23 ✅ Push notifications
22. M2-21 ✅ Manage representatives
23. M2-24 ✅ Job runner
24. M2-22 ✅ Consent reminder

## Owner steps of M2

Each slice adds its steps here. None of them stops the building.

1. M2-13 and M2-18: the owner did steps 1 to 4 of `docs/R2_SETUP.md` on 2026-12-27 (both EU buckets, the key and `.env`). Still to do: step 5, the test with a real photo and a made-up ID image. It can be done now, after `goose up`.
2. M2-25: follow `docs/WHATSAPP_SETUP.md` to get a WhatsApp Business number, put it in `internal/config/constants.go` and add the two secrets to `.env`. Until then a made-up number is used and the feature is off. The test needs `goose up` first.
3. Every slice: run `goose up` once, after the last slice. It adds all the new tables to `ejaab-dev`. M2-16 and M2-09 only add a new table, M2-01, M2-02, M2-04, M2-05, M2-06, M2-07 and M2-08 only new, empty columns, M2-03 both, M2-12 only the new setting, M2-13 a new table and a new setting, M2-18 only a new table, M2-19 only two new tables, M2-23 and M2-24 only a new table, M2-22 only a new setting and a new, empty column, M2-21 a new table, new empty columns and wider rules for two tables, M2-15, M2-17 and M2-25 new tables and new columns, M2-20 only a new column that is filled in for each role, and M2-11 and M2-14 only new columns with the default answers, so no data can be lost.
4. M2-16: read the starting options in `migrations/00014_create_options.sql`. Wrong or missing ones can be changed later in the dashboard.
5. M2-19: read the text that a candidate agrees to: "I agree to this profile, and I agree that Farhan Ahmed manages it for me." The spec had no text, so this one was written while building. To change it, tell the next session.

## Test with the apps

The owner decided on 2026-12-27 to do these in the real apps, because the apps are not built yet. Until then, Google and Apple login have only been tested with fake accounts.

**When `ejaab-admin` has the screens:**

1. M1-14: log in as an admin and check that the role is right (`GET /api/v1/admin/me`).
2. M1-16: add, change, remove and re-add an admin.
3. M1-18: change the open markets from `PK` to `PK,GB` and back to `PK`.
4. M1-15: check that the login and all those changes are in the audit log.
5. M2-16: add a profession, rename it, hide it and show it again.
6. M2-12: change the Mandatory limit from 5 to 7 and back to 5. Then try 21: it must be refused.
7. M2-13: do the same with the photo limit (16 at first).
8. M2-22: change the days before a consent reminder from 14 to 7 and back to 14. Then try 91: it must be refused.
9. M3-02: with made-up pictures, open a submitted check as a Verification Officer: the images, main photo and details must show. Approve it with a made-up number. Then approve another candidate with the same number and document type: it must be refused. Reject that one with "already used". Both decisions must be in the audit log, without a name. Log in as a Moderator: the queue must be refused.
10. M3-04: as a Moderator, open the profile of a candidate who was approved in step 9: the photos, the selfie and all answers must show, but no ID, date of birth or phone number. A profile whose identity still waits must not be in the queue. Let a candidate write "Looking for a fair girl, Rajput family only" first: "fair girl" and "Rajput" must be pointed out. The view must be in the audit log. Log in as a Verification Officer: this queue must be refused.
11. M3-05: as a Moderator, open the profile from step 10 and let the candidate change a photo meanwhile. Approve: it must say that the profile has changed. Open it again and reject it with "caste or complexion" and a note. Then let the candidate correct it and submit, and approve it. Both decisions must be in the audit log.
12. M3-08: open the check of a representative: it must be marked as representative and show their name, ID and selfie, but no gender, date of birth or main photo. Approve it with a made-up number. Then approve a candidate with the same number and document type: it must work. Approve another representative with it: it must be refused.
13. M3-10: after the change of step 33 on the phone, open the check: it must be marked as a change and show the old and new surname. Reject it with "details mismatch": the profile must keep the old name and stay live. After Ali sends it again, approve it with the same made-up number: the new name must show. Then open the review of the new main photo: only that photo and the selfie must show. Reject it with "photo not you": it must stay in the album, but not first.
14. M3-13: open the home page as a Super Admin: the three numbers must be the same as in the queues. Decide one check and open it again: that number must be one lower. Log in as a Verification Officer: only the identity number must show. As a Moderator: only the profile and edit numbers. As Support: no numbers and no error.
15. M3-14: as Support, search for part of a surname, then for an email: the right people must show, the newest first. Search for "ab": it must be refused. Open a candidate: the statuses, age, city and representatives must show, but no ID, photo, phone number or date of birth. Open the representative: the profile he manages must show. Copy a candidate's ID from the audit log and search for it: only that candidate must show. Both opened users must be in the audit log, as `user_viewed`.

**When `ejaab-mobile` has the screens:**

1. M1-07: follow `docs/GOOGLE_SETUP.md` and add `GOOGLE_CLIENT_IDS` to `.env`. Then log in with Google.
2. M1-08: follow `docs/APPLE_SETUP.md` and add `APPLE_CLIENT_IDS` to `.env`. Then log in with Apple on an iPhone.
3. M1-20: allow analytics, then refuse. After each one, check `analyticsConsent` in `GET /api/v1/account`.
4. M1-19: log in, then find the new `logged_in` row in the table `activity_events` in Neon. An empty country and city are normal on your own computer.
5. M2-01: save the basics, then open the profile again. Check the name, the city and the age.
6. M2-02: choose an education, a field of study and a profession, and add a job title. Then try a job title with a phone number: it must be refused.
7. M2-03: add two languages with a level, and a height. Then save again with other languages: only the new ones must be there.
8. M2-04: write the three texts, one with a line break, and read them again. Then add a phone number to "About my family": it must be refused.
9. M2-05: choose a sect and a movement, then change the sect: the old movement must be gone. Then correct the gender: the hijab or beard answer must be empty.
10. M2-06: say that you have children who live with you, then change it to no children: the "live with me" answer must be empty.
11. M2-07: say that you are willing to relocate and choose two countries. Then empty the relocation answer but keep the countries: it must be refused.
12. M2-08: answer all five questions and read them again. Then empty the revert answer: it must be empty, not "No".
13. M2-09: prefer an age of 25 to 30 as Mandatory and "never smokes" as Preferred, and read them again. Then prefer a living arrangement, and empty your own living arrangement answer: that preference must be gone.
14. M2-10: choose "Prefer not to say" for sect. The app must show the warning, and the answer must still be saved.
15. M2-12: make five preferences Mandatory, then a sixth: it must be refused with a message. Change one to Preferred and try again: it must work.
16. M2-11: open the privacy settings: "only people who meet my Mandatory preferences" must be chosen. Choose "anyone verified" and open them again: it must be kept.
17. M2-13: add three photos and make the last one the main photo. Remove one. Then choose a picture that is not a JPEG: the app must turn it into one.
18. M2-14: set one photo to "Only me", then the album to "Accepted connections": the photo must stay "Only me". Then try to set a photo to "Verified users": it must be refused. Turn the blur on and open the settings again: it must be kept.
19. M2-15: set "smoking" to "Only me", turn on "first name only", and open the settings again: both must be kept. Then add a phone number without choosing Private or Open: it must be refused. Choose Private and try again, then remove the number.
20. M2-25: after `docs/WHATSAPP_SETUP.md`, tap "Verify with WhatsApp", send the message and go back to the app: the number must be verified. Change it from Private to Open: it must stay verified. Change the number: it must not be verified.
21. M2-17: as a representative, save your name and make a draft for your son. Fill in a section and add a photo, then open the privacy settings: it must be refused. Correct the date of birth, then cancel the draft: it must be gone, and you can start a new one.
22. M2-18: choose "national ID card" and send the front, back and a selfie: all three must show as sent. Choose a driving licence from Pakistan: it must be refused. Change to a passport: the front and back must be gone, and the selfie must stay. Use made-up pictures. As a representative, try the selfie: it must be refused.
23. M2-19: as a representative with a draft, make a link and send it to a second phone. Open it there: the first name, your name and your relationship must show before the login. Log in with a new account and agree: the profile must be there, and the app asks for the selfie. Open the link again: it must no longer work. Then make a new draft with another representative, send its link by email and refuse it: the draft must be gone.
24. M2-20: as the candidate, open your representatives and make your father an Assistant. On his phone, the profile must open, but a change must be refused. Make him a Full manager and switch off "upload photos": he can change an answer, but not add a photo. Make him a Wali: he can only read, and the app shows no switches.
25. M2-23: on a real phone, log in as the candidate and allow notifications. Let your representative change an answer: the phone must show "There is an update to your profile.", without a name. Log out and let them change another answer an hour later: the phone must stay silent, and an email must arrive.
26. M2-21: as the candidate, add an Assistant and send the link to a second phone. Log in there with a new representative account, save a name and accept as "mother": the profile must not open yet, and the candidate must get a notification. Confirm: the profile must open. Open the history: both steps must be there. Add people until there are 3: a fourth must be refused. Remove the Assistant: their next tap must fail, and they must be notified.
27. M2-22: set `consent_reminder_days` to 1. As a representative with a draft, make a link and don't open it. Keep the server running, or start it again later. At the first 10:00 (Pakistan time) that is more than 24 hours later, "A profile you manage is still waiting for the candidate." must arrive, and not again the next day. Then set it back to 14.
28. M3-01: submit a profile without a selfie: the app must say what is missing. Take the selfie and submit: both statuses must be "pending". Then try to change your name: it must be refused. Change your city: it must work.
29. M3-03: reject a made-up check with "selfie unclear" in the dashboard. The phone must show "There is news about your Ejaab review.", and the app the reason. Take a new selfie and submit: the queue must have a new check with the new selfie. Then reject it with "fake document": submitting and sending images must be refused.
30. M3-05: after a moderator rejected your profile, the phone must show "There is news about your Ejaab review.", and the app the reasons and the note. Correct the profile and submit: only the profile must be "pending", and the identity must stay "verified". After the approval, the app must say that others can find you. Then try to remove your main photo, and to empty your sect: both must be refused.
31. M3-08: as a representative, send your own made-up ID and selfie and submit. Then try to change your name: it must be refused. The ID that you sent for your son must still be there, unchanged. After an officer decides, your phone must show "There is news about your Ejaab review.", and your son's status must be the same as before.
32. M3-12: open the app as a representative while neither you nor your son is verified: it must say that both must verify. After an officer approves you, only your son must be left, and after his approval nobody.
33. M3-09 and M3-10: with a verified and approved profile, change your surname and city together: the app must ask first. Say no: neither may change. Say yes: the city must change, and the old surname must stay until an officer approves the new one. Submit it: you can't change or cancel it now. Then choose another main photo: the app must ask, and the current one must stay first until a moderator approves the new one.
34. M3-11: with a verified and approved profile, let an officer approve a made-up ID that expires tomorrow (in UTC). Keep the server running: at the next 10:00 (Pakistan time) "Please check your ID document in Ejaab." must arrive, and the app must let you send a new front image. Send nothing: at 10:00 on the day after the last day the same text must arrive once more, the status must be "expired" and the profile hidden. Then send a new front and submit it. In the dashboard it must be marked as `expiry`. After the approval others must find you again, without a new profile review.
35. M4-01: with two verified and approved women, search as a verified man: both must show, the newest first. Filter on the city of one: only she must show. Let her set "residence" to "Only me" and search again: with the filter she must be gone, without it her card must have no country and city. Log in as a Wali and search: it must be refused.
36. M4-03: upload a new photo for one of the women of step 35 and turn on "Blur until I accept". Search as the verified man: her photo must be blurred. Turn blur off and search again: it must be clear. Then search as a man who is not verified: the cards must show only age, city and profession, and a filter on sect must be refused.
37. M4-04: as the verified man of step 35, open the profile of one of the women: her answers must show, but not her movement, madhhab, existing children, date of birth or phone number. Let her set "smoking" to "Selected users" and select him: he must see it, and another verified man must not. Let her remove him: it must be empty the next time he opens her profile. Log in as her representative and open the list of selected users: it must be refused.
38. M4-07: in `ejaab-admin`, open the settings and change `min_match_score` from 40 to 60: the audit log must show it. Try 101: it must be refused. Then set it back to 40.
39. M4-08: in `ejaab-mobile`, start to make a preference Mandatory. With fewer than 20 test profiles of the other gender, no sentence about the effect must show, and the preference can still be saved.
40. M4-11: in `ejaab-admin`, open the settings and change `daily_recommendations` from 10 to 5: the audit log must show it. Try 21: it must be refused. Then set it back to 10. Start the server once, and start it again the next day: the log must show "recommendations made" and "job done", without any names.
41. M4-12: in `ejaab-mobile`, open the recommendations as the verified man of step 35: the women who fit must show, each with sentences and without a score. Mark one as "Not interested": she must be gone there and in the search. Undo it in the "Not interested" list: she must be back. Mark her as his representative who may shortlist: the list must show the name of the representative.
42. M4-13: in `ejaab-mobile`, as the verified man of step 35, make the city of only one of the women Mandatory. The next day, the other woman must be in Close matches with the sentence about her city, and not in the recommendations. Let her set "residence" to "Only me": the card must then only say "One of your Mandatory preferences is not met."
43. M4-14: in `ejaab-mobile`, as the verified man of step 35, save one of the women: she must be in the shortlist, and her card in the search must show that. Save the other one as his representative who may shortlist: he must see her with the name of the representative. Mark her as "Not interested": she must leave the shortlist. Save her again from the "Not interested" list: she must be back in the shortlist and in the search. Log in as a Wali: saving must be refused.
44. M5-01: in `ejaab-mobile`, as the verified man of step 35, invite one of the women: her phone must show "You have a new invitation.", without a name, and he must be in her received list. Invite her again: it must be refused. Let the other woman make "never smokes" Mandatory while he smokes: her profile must not let him invite her, without a reason. Let her choose "anyone verified": now it must work. After M5-09, let the first woman hide her profile: his sent list must say "This profile is no longer available to you."
45. M5-02: in `ejaab-admin`, change `daily_invitations` from 30 to 1: the audit log must show it. Try 101: it must be refused. In `ejaab-mobile`, as a verified man who sent nothing today, invite one woman: his sent list must say that 0 are left. Invite another one, also as his representative: it must be refused until tomorrow. Then set it back to 30.
46. M5-03: in `ejaab-mobile`, as a verified man, invite a woman with the note "Call me: 0300 1234567": it must be refused. Try "only Rajput": it must be refused too. Then write "We are a Syed family from Multan": it must be sent, and both must see the note with the invitation.
47. M5-11: in `ejaab-mobile`, as the man of step 44, open the history: the invitations of steps 44 to 46 must be there, the newest first, with who sent each one, him or his representative. The woman must see that she received it. His representative who may send invitations must see the same list as he does. A Wali must be refused.
48. M5-04: in `ejaab-mobile`, let one woman turn on "Blur until I accept" and "first name only". Invite her as the representative of the man of step 35, who also has a Wali: she must read that a wali can read his chats, without a name. Her own representative must not be able to accept. Let her accept: his phone and his representative's must show "An invitation was accepted.", both must be in each other's connections, and he must see her surname and clear photos. Invite another woman, withdraw it, and do that once more: the third time must be refused.
49. M5-05: in `ejaab-mobile`, as the verified man of step 35, save a woman in the shortlist and invite her. Let her reject it: his phone must show nothing, she must be gone from his search and shortlist, and his sent list must say "This profile is no longer available to you." She must still find him. Let her invite him: he must see the invitation and open her profile again, and the old line must be gone from his sent list.
50. M5-08: in `ejaab-mobile`, as the woman who is connected with the man of step 35, try to hide from him: it must be refused, because you are connected. End the connection: his phone must show nothing, he must no longer find her, and she must still find him. Then block him: neither must find the other, and he must be in her blocked list. Unblock him: she must find him again, but he must not find her. As another woman without an invitation from him, hide from him and undo it: he must find her again. His representative must not be able to do any of this.
51. M5-09: in `ejaab-mobile`, as a woman who is connected with one man and has a pending invitation from another, hide your profile in the privacy settings. The connected man must still open her profile. The other one must not find her, and his sent list must say "This profile is no longer available to you." She must still find people, but not be able to invite them, and her recommendations must be empty. Accept the pending invitation: both must be connected, and he must open her profile again. Show the profile again: everyone must find her at once.
52. M5-10: in `ejaab-mobile`, as a woman who is connected with one man, let another man invite her, and let her invite a third one. Then mark "Found my match", say that you met on Ejaab and agree to be contacted. Both open invitations must say "This candidate is no longer looking" on the phones of the two men, without her name, and must be gone from her own lists. The connected man must still open her profile, and nobody new must find her. Take the consent back: it must stay off when you open the settings again. Then show the profile again: she must be found, and the second man must be able to invite her again.
53. M5-12: in `ejaab-mobile`, let a woman add a phone number as Private and invite a man: her profile must not show him the number. After he accepts, it must, with "Not verified". End the connection: it must be gone. Let her change it to Open: another verified man must see it. Let her make "never smokes" Mandatory while he smokes: it must be gone, without a reason. Let her choose "anyone verified": he must see it again.
54. M5-06: in `ejaab-admin`, set `invitation_reminder_days` to 1. In `ejaab-mobile`, as a verified man, invite a woman, and don't answer. Keep the server running, or start it again later. At the first 10:00 (Pakistan time) that is more than 24 hours later, her phone must show "An invitation is waiting for your answer.", and not again the next day. Then set it back to 7.
55. M5-07: in `ejaab-admin`, set `invitation_expiry_days` to 1. This also ends every other invitation on `ejaab-dev` that waits longer than a day. In `ejaab-mobile`, as a verified man, invite a woman who never had an invitation from him, and don't answer. Keep the server running, or start it again later. After the first 10:00 (Pakistan time) that is more than 24 hours later, his sent list must say that it expired, it must be gone from her list, and nobody gets a notification. Invite her again and wait once more: now he must not find her, and she must still find him. Then set it back to 90.
56. M6-01: in `ejaab-mobile`, on two phones, log in as two connected people: each must have a chat with the other, also if they connected before this slice. Send a message: it must be on the other phone within 2 seconds. Turn off the network of one phone, send it two messages, and turn it on again: both must be there, in the right order. End the connection: both must still read the chat, neither can write, and nothing says who ended it. Connect again: the same chat must open with the old messages.
57. M6-04: in `ejaab-mobile`, log in as a verified Full manager of one of the two people of step 56: all earlier messages must be there. Send a message: the other person must see it under the first name and the relationship of the representative, and the candidate under the full name. The other person's chat must say that a representative reads along. In the candidate's app, switch off "send messages": the representative must still read, but not write. Remove the representative while their app shows the chat: no new message may arrive there, and the old ones keep their name.
58. M6-02: in `ejaab-mobile`, with the two people of step 56 on two phones: close the app on one phone and send it a message. It must say "sent". Open the app there, but not the chat: now "delivered". Open the chat: now "read", at once. Switch off read receipts on one phone: after loading the chat again, neither sees "read" any more, also on older messages, but "delivered" still works. Switch them on again: "read" is back. Let a representative of the receiver open a new message first: it must not say "read".
59. M6-03: in `ejaab-mobile`, with the two people of step 56 on two phones: open the app on both: each must see "online". Close it on one phone: the other must show when that person was last seen. Type on one phone: the other must say so within 2 seconds, and stop about 5 seconds after you stop. Let a representative type: the other person must see their first name and relationship. Switch off the online status on one phone: the other must at once show neither online, last seen nor typing, while the first still sees them. End the connection: nobody sees it any more.
60. M6-05: in `ejaab-mobile`, with the two people of step 56, send "bit.ly/abc": the app must say that links are not allowed, and the other phone must get nothing. Send a phone number, an email address and "3.5 years": all three must arrive. Send more than 30 short messages within a minute: the app must ask you to wait, and a minute later sending must work again.
61. M6-11: in `ejaab-mobile`, with the two people of step 56 on two phones, close the app on one and send it three messages: that phone must show "You have a new message." once, without a name. Open the chat, close the app, and send another: it must show it again. Open the app, but not the chat, and send one: no notification. Then switch messages off in the notification settings, close the app and send one: nothing may come. Switch it on again and send one: it must come.
62. M6-07: in `ejaab-mobile`, with the two people of step 56 on two phones, send a message and edit it: the other phone must at once show the new text with "Edited", without a notification. Save the same text again on a new message: no "Edited". Open a message on the other phone and wait 15 minutes: it can't be edited any more, but one that was not opened still can. Switch off read receipts on one phone and send a message: it can be edited only for 15 minutes, opened or not. A representative must not be able to edit the candidate's message.
63. M6-08: in `ejaab-mobile`, with the two people of step 56 on two phones, archive the chat on one phone: it must leave the inbox there and be under "Archived", and the other phone must show no change. Take it out again: it must be back in its place. Archive it again and send a message from the other phone: it must come back by itself. A representative who archives it must not change the candidate's inbox. End the connection: the chat must still go into the archive.
64. M6-09: in `ejaab-mobile`, with the two people of step 56 on two phones, open the chat on one phone. On the other, make a verified representative a wali: the open chat must at once say that a wali reads along, without a notification. Log in as the wali: all earlier messages must be there, new ones must arrive by themselves, and there must be no way to write. The sender must not see "read" when only the wali opened it. Take the role away: the wali's app must no longer open the chats, and the line must disappear on the other phone.
65. M6-10: in `ejaab-mobile`, with the two people of step 56, hide the profile of one of them from everyone: both must still write to each other. Show it again.
66. M6-06: start the image model. In `ejaab-mobile`, with the two people of step 56 on two phones, send a normal photo: it must be on the other phone within 30 seconds. Stop the image model and send another: the sender must see that it is being checked, and the other phone nothing. In `ejaab-admin`, the home page must count it. Open it as a moderator: only the image must show, without names. Approve it: it must arrive as the newest message. Do the same once more and reject it: the sender must see that it was not delivered, and the other phone nothing.

**Before the API goes live:**

1. M1-19: follow `docs/LOCATION_SETUP.md` to install the location file and set `LOCATION_FILE`.
2. M2-25: in Meta's dashboard, set the Callback URL to the address of the live server.

## Waiting

- M7-07: a deactivated person must not be able to write in their own chats. M6-10 pauses a chat only for the other side
- Tests: on the owner's computer, `go test ./...` can now fail with `out of shared memory`, because too many test databases are made at the same moment. `go test -p 3 ./...` runs the same tests and passes. On 2026-12-31 it also failed with `-p 3`. If that happens, run the packages that failed again with `go test -p 2 -parallel 6 <packages>`. Three groups of packages at the same time, each with `go test -p 1 -parallel 4`, also passed, in about 7 minutes. On 2027-01-01, `internal/verification` failed once with `CloseIdleConnections called`: the fake servers of two tests got in each other's way. Running that package again passed. `TestHowLongAMessageCanBeEdited` in `internal/chat` can fail on a busy computer, because it allows only 1 second between two steps. Alone it passes
- M7-10: a chat image that was rejected or not delivered stays in the chat bucket (M6-06). Decide how long we keep it
- M7-04: a final ID rejection (M3-02) can't be undone until appeals exist
- M7-10: decide how long we keep a draft that the candidate never answers (M2-22). Now it stays until the representative cancels it
- M7-10: if R2 fails while an old ID image or selfie is deleted, the file stays in the bucket and only its ID is in the log (M2-18). M7-10 should also delete the files in the ID bucket that no candidate has
- M7-10: whatever deletes a photo file must also delete its blurred copy, `<photo ID>-blurred` (M4-03)
- Later: the job of M4-11 takes about 9 seconds for 2,000 people (measured on the owner's computer, 2026-12-31), and 4 times as long for twice as many. A job may take 4 minutes, so look for a better way before there are about 8,000 people. The log shows the duration. Also, whoever fits nobody makes the server read everyone each time they open the recommendations (M4-12), and so does whoever has a Mandatory preference but no close match (M4-13)
- Before real users: deleted accounts, and drafts that the candidate refused, are now kept 1 year, with their ID images (owner, 2026-12-27; it was 3 months). Ask the lawyer to check this together with OQ-007
- Before real users: the lawyer's answer about consent for religious data (OQ-012), because M2-05 is built without a consent step
- Before real users: ask the lawyer to check the consent text of M2-19 too, together with OQ-012
- M8: from M2-22 on, a running server asks the database every minute if a job is due, so Neon never goes to sleep. Check that the Neon plan has enough hours for the live server. On your own computer, stop the server when you are not using it
- M9: the user web app will call the API through its own Next.js server, so without a change all web users share one login limit. The mobile app calls the API directly (DEC-199)
- M8: if hosting puts another server in front of the API, change how the internet address is read, or all users share one login limit and every event gets a wrong location. The live server also needs the location file (`docs/LOCATION_SETUP.md`), updated from time to time
- Before real users: Resend keeps its email logs, with email addresses, in the US, but NFR-SEC-034 says EU hosting. Decide whether to accept this (owner, with the lawyer)
