// Ejaab API: the one server used by the mobile, web and admin apps.
package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/mabid-se/ejaab-api/internal/accounts"
	"github.com/mabid-se/ejaab-api/internal/activity"
	"github.com/mabid-se/ejaab-api/internal/admin"
	"github.com/mabid-se/ejaab-api/internal/apidocs"
	"github.com/mabid-se/ejaab-api/internal/auth"
	"github.com/mabid-se/ejaab-api/internal/chat"
	"github.com/mabid-se/ejaab-api/internal/config"
	"github.com/mabid-se/ejaab-api/internal/health"
	"github.com/mabid-se/ejaab-api/internal/httpx"
	"github.com/mabid-se/ejaab-api/internal/invitations"
	"github.com/mabid-se/ejaab-api/internal/jobs"
	"github.com/mabid-se/ejaab-api/internal/matching"
	"github.com/mabid-se/ejaab-api/internal/notify"
	"github.com/mabid-se/ejaab-api/internal/options"
	"github.com/mabid-se/ejaab-api/internal/profiles"
	"github.com/mabid-se/ejaab-api/internal/storage"
	"github.com/mabid-se/ejaab-api/internal/verification"
	"github.com/mabid-se/ejaab-api/internal/whatsapp"
)

// contract is openapi.yaml, copied into the program for the Swagger page. The
// copy is made here because go:embed can't read a file from a parent folder.
//
//go:embed openapi.yaml
var contract []byte

// healthHandler answers "ok" so we can check the server is alive.
//
// Go idea: every handler gets w (where you write the response) and
// r (the incoming request).
func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("ok"))
}

// newRouter connects each URL to the function that handles it.
//
// Go idea: this router is called a "mux". The HTTP method is part of the
// pattern, so "GET /health" does not answer POST requests.
func newRouter(pool *pgxpool.Pool, login auth.Service, photos, idImages, chatImages storage.Bucket, imageModelURL string, fingerprintKey []byte, wa whatsapp.Service, showDocs bool) http.Handler {
	notifier := notify.Service{Pool: pool, Email: login.Email, ExpoURL: notify.ExpoURL}
	live := chat.NewLive(pool, chatImages)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /health/ready", health.Ready(pool))
	mux.HandleFunc("POST /api/v1/auth/email-code", login.RequestCode)
	mux.HandleFunc("POST /api/v1/auth/email-code/verify", login.VerifyCode)
	mux.HandleFunc("POST /api/v1/auth/google", login.LogInWithGoogle)
	mux.HandleFunc("POST /api/v1/auth/apple", login.LogInWithApple)
	mux.HandleFunc("POST /api/v1/auth/refresh", login.Refresh)
	mux.HandleFunc("POST /api/v1/auth/logout", login.Logout)
	mux.HandleFunc("GET /api/v1/account", login.ForUser(accounts.Get(pool)))
	mux.HandleFunc("PUT /api/v1/account/type", login.ForUser(accounts.SetType(pool)))
	mux.HandleFunc("PUT /api/v1/account/country", login.ForUser(accounts.SetCountry(pool)))
	mux.HandleFunc("PUT /api/v1/account/candidate", login.ForUser(accounts.SetCandidate(pool)))
	mux.HandleFunc("PUT /api/v1/account/analytics-consent", login.ForUser(accounts.SetAnalyticsConsent(pool)))
	mux.HandleFunc("GET /api/v1/account/notifications", login.ForUser(accounts.GetNotificationSettings(pool)))
	mux.HandleFunc("PUT /api/v1/account/notifications", login.ForUser(accounts.SetNotificationSettings(pool)))
	mux.HandleFunc("PUT /api/v1/representative", login.ForUser(accounts.SetRepresentativeName(pool)))
	mux.HandleFunc("POST /api/v1/representative/candidate", login.ForUser(accounts.CreateDraft(pool)))
	mux.HandleFunc("PATCH /api/v1/representative/candidate", login.ForUser(accounts.CorrectDraft(pool)))
	mux.HandleFunc("DELETE /api/v1/representative/candidate", login.ForUser(accounts.CancelDraft(pool)))
	mux.HandleFunc("POST /api/v1/representative/consent-link", login.ForUser(accounts.CreateConsentLink(pool, login.Email)))
	mux.HandleFunc("POST /api/v1/links/view", accounts.ViewLink(pool))
	mux.HandleFunc("POST /api/v1/links/accept", login.ForUser(accounts.AcceptLink(notifier)))
	mux.HandleFunc("POST /api/v1/links/decline", accounts.DeclineLink(pool))
	mux.HandleFunc("GET /api/v1/option-lists/{list}", login.ForUser(options.Get(pool)))
	mux.HandleFunc("GET /api/v1/profile", login.ForUser(profiles.Get(pool)))
	mux.HandleFunc("PUT /api/v1/profile/basics", login.ForUser(profiles.SetBasics(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/education-and-work", login.ForUser(profiles.SetEducationAndWork(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/languages-and-height", login.ForUser(profiles.SetLanguagesAndHeight(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/texts", login.ForUser(profiles.SetTexts(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/religion", login.ForUser(profiles.SetReligion(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/marital-status-and-children", login.ForUser(profiles.SetMaritalStatusAndChildren(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/family-and-relocation", login.ForUser(profiles.SetFamilyAndRelocation(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/career-and-lifestyle", login.ForUser(profiles.SetCareerAndLifestyle(notifier)))
	mux.HandleFunc("GET /api/v1/profile/preferences", login.ForUser(profiles.ListPreferences(pool)))
	mux.HandleFunc("PUT /api/v1/profile/preferences/{field}", login.ForUser(profiles.SetPreference(notifier)))
	mux.HandleFunc("DELETE /api/v1/profile/preferences/{field}", login.ForUser(profiles.DeletePreference(notifier)))
	mux.HandleFunc("POST /api/v1/profile/preferences/{field}/effect", login.ForUser(matching.PreviewMandatory(pool)))
	mux.HandleFunc("GET /api/v1/profile/privacy", login.ForUser(profiles.GetPrivacy(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/invitations", login.ForUser(profiles.SetWhoCanInvite(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/photos", login.ForUser(profiles.SetPhotoPrivacy(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/fields", login.ForUser(profiles.SetFieldVisibility(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/name", login.ForUser(profiles.SetNamePrivacy(pool)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/chat", login.ForUser(profiles.SetChatPrivacy(pool, live.PresenceSwitched)))
	mux.HandleFunc("PUT /api/v1/profile/privacy/visibility", login.ForUser(profiles.SetProfileVisibility(pool)))
	mux.HandleFunc("PUT /api/v1/profile/found-match", login.ForUser(profiles.SetFoundMatch(pool)))
	mux.HandleFunc("PUT /api/v1/profile/phone", login.ForUser(profiles.SetPhone(pool)))
	mux.HandleFunc("DELETE /api/v1/profile/phone", login.ForUser(profiles.DeletePhone(pool)))
	mux.HandleFunc("POST /api/v1/profile/phone/verification", login.ForUser(profiles.StartPhoneVerification(pool, wa)))
	mux.HandleFunc("GET /api/v1/profile/photos", login.ForUser(profiles.ListPhotos(pool, photos)))
	mux.HandleFunc("POST /api/v1/profile/photos", login.ForUser(profiles.AddPhoto(notifier, photos)))
	mux.HandleFunc("PUT /api/v1/profile/photos/order", login.ForUser(profiles.OrderPhotos(notifier)))
	mux.HandleFunc("DELETE /api/v1/profile/photos/{id}", login.ForUser(profiles.DeletePhoto(notifier)))
	mux.HandleFunc("PUT /api/v1/profile/photos/{id}/visibility", login.ForUser(profiles.SetPhotoVisibility(pool)))
	mux.HandleFunc("POST /api/v1/search", login.ForUser(matching.Search(pool, photos)))
	mux.HandleFunc("GET /api/v1/candidates/{id}", login.ForUser(matching.OpenProfile(pool, photos)))
	mux.HandleFunc("GET /api/v1/recommendations", login.ForUser(matching.ListRecommendations(pool, photos, time.Now)))
	mux.HandleFunc("GET /api/v1/close-matches", login.ForUser(matching.ListCloseMatches(pool, photos, time.Now)))
	mux.HandleFunc("GET /api/v1/not-interested", login.ForUser(matching.ListNotInterested(pool, photos)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/not-interested", login.ForUser(matching.MarkNotInterested(pool)))
	mux.HandleFunc("DELETE /api/v1/candidates/{id}/not-interested", login.ForUser(matching.UndoNotInterested(pool)))
	mux.HandleFunc("GET /api/v1/shortlist", login.ForUser(matching.ListShortlist(pool, photos)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/shortlist", login.ForUser(matching.AddToShortlist(pool)))
	mux.HandleFunc("DELETE /api/v1/candidates/{id}/shortlist", login.ForUser(matching.RemoveFromShortlist(pool)))
	mux.HandleFunc("POST /api/v1/invitations", login.ForUser(invitations.Send(notifier, photos, time.Now)))
	mux.HandleFunc("GET /api/v1/invitations/sent", login.ForUser(invitations.ListSent(pool, photos, time.Now)))
	mux.HandleFunc("GET /api/v1/invitations/received", login.ForUser(invitations.ListReceived(pool, photos)))
	mux.HandleFunc("POST /api/v1/invitations/{id}/accept", login.ForUser(invitations.Accept(notifier, photos, live)))
	mux.HandleFunc("POST /api/v1/invitations/{id}/reject", login.ForUser(invitations.Reject(pool)))
	mux.HandleFunc("POST /api/v1/invitations/{id}/withdraw", login.ForUser(invitations.Withdraw(pool)))
	mux.HandleFunc("GET /api/v1/connections", login.ForUser(invitations.ListConnections(pool, photos)))
	mux.HandleFunc("POST /api/v1/connections/{id}/end", login.ForUser(invitations.EndConnection(pool, live)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/block", login.ForUser(invitations.Exclude(pool, live, invitations.Blocked)))
	mux.HandleFunc("DELETE /api/v1/candidates/{id}/block", login.ForUser(invitations.UndoExclude(pool, invitations.Blocked)))
	mux.HandleFunc("PUT /api/v1/candidates/{id}/hide", login.ForUser(invitations.Exclude(pool, live, invitations.HiddenFrom)))
	mux.HandleFunc("DELETE /api/v1/candidates/{id}/hide", login.ForUser(invitations.UndoExclude(pool, invitations.HiddenFrom)))
	mux.HandleFunc("GET /api/v1/blocked", login.ForUser(invitations.ListExcluded(pool, invitations.Blocked)))
	mux.HandleFunc("GET /api/v1/hidden-from", login.ForUser(invitations.ListExcluded(pool, invitations.HiddenFrom)))
	mux.HandleFunc("GET /api/v1/chats", login.ForUser(chat.List(live, photos)))
	mux.HandleFunc("GET /api/v1/chats/{id}", login.ForUser(chat.Get(live, photos)))
	mux.HandleFunc("GET /api/v1/chats/{id}/messages", login.ForUser(chat.ListMessages(live)))
	mux.HandleFunc("POST /api/v1/chats/{id}/messages", login.ForUser(chat.Send(live, notifier)))
	mux.HandleFunc("PATCH /api/v1/chats/{id}/messages/{messageId}", login.ForUser(chat.Edit(live)))
	mux.HandleFunc("PUT /api/v1/chats/{id}/images/{messageId}", login.ForUser(chat.SendImage(live, notifier, imageModelURL)))
	mux.HandleFunc("POST /api/v1/chats/{id}/read", login.ForUser(chat.Read(live)))
	mux.HandleFunc("PUT /api/v1/chats/{id}/archive", login.ForUser(chat.SetArchived(pool, true)))
	mux.HandleFunc("DELETE /api/v1/chats/{id}/archive", login.ForUser(chat.SetArchived(pool, false)))
	mux.HandleFunc("GET /api/v1/live", login.ForUserUntil(live.Open))
	mux.HandleFunc("GET /api/v1/invitations/history", login.ForUser(invitations.ListHistory(pool)))
	mux.HandleFunc("GET /api/v1/profile/selected-users", login.ForUser(matching.ListSelectedUsers(pool, photos)))
	mux.HandleFunc("PUT /api/v1/profile/selected-users/{id}", login.ForUser(matching.SelectUser(pool)))
	mux.HandleFunc("DELETE /api/v1/profile/selected-users/{id}", login.ForUser(matching.UnselectUser(pool)))
	mux.HandleFunc("PUT /api/v1/push-token", login.ForUser(accounts.SetPushToken(pool)))
	mux.HandleFunc("GET /api/v1/profile/representatives", login.ForUser(accounts.ListRepresentatives(pool)))
	mux.HandleFunc("POST /api/v1/profile/representatives", login.ForUser(accounts.InviteRepresentative(notifier)))
	mux.HandleFunc("POST /api/v1/profile/representatives/{id}/confirm", login.ForUser(accounts.ConfirmRepresentative(notifier, live.ReadersChanged)))
	mux.HandleFunc("DELETE /api/v1/profile/representatives/{id}", login.ForUser(accounts.RemoveRepresentative(notifier, live.ReadersChanged)))
	mux.HandleFunc("GET /api/v1/profile/history", login.ForUser(profiles.GetHistory(pool)))
	mux.HandleFunc("PATCH /api/v1/profile/representatives/{id}", login.ForUser(accounts.ChangeRepresentative(notifier, live.ReadersChanged)))
	mux.HandleFunc("GET /api/v1/profile/review", login.ForUser(verification.GetReview(pool)))
	mux.HandleFunc("POST /api/v1/profile/submit", login.ForUser(verification.Submit(notifier)))
	mux.HandleFunc("DELETE /api/v1/profile/identity-change", login.ForUser(verification.CancelChange(notifier)))
	mux.HandleFunc("GET /api/v1/identity", login.ForUser(verification.GetIdentity(pool)))
	mux.HandleFunc("PUT /api/v1/identity/document", login.ForUser(verification.SetDocument(notifier, idImages)))
	mux.HandleFunc("PUT /api/v1/identity/images/{kind}", login.ForUser(verification.SetImage(notifier, idImages)))
	mux.HandleFunc("GET /api/v1/representative/identity", login.ForUser(verification.GetOwnIdentity(pool)))
	mux.HandleFunc("PUT /api/v1/representative/identity/document", login.ForUser(verification.SetOwnDocument(pool, idImages)))
	mux.HandleFunc("PUT /api/v1/representative/identity/images/{kind}", login.ForUser(verification.SetOwnImage(pool, idImages)))
	mux.HandleFunc("POST /api/v1/representative/identity/submit", login.ForUser(verification.SubmitOwn(pool)))
	mux.HandleFunc("DELETE /api/v1/representative/identity-change", login.ForUser(verification.CancelOwnChange(pool)))
	mux.HandleFunc("POST /api/v1/events", login.ForUserOrGuest(activity.Record(pool, login.Places)))
	mux.HandleFunc("GET /api/v1/webhooks/whatsapp", wa.CheckWebhook)
	mux.HandleFunc("POST /api/v1/webhooks/whatsapp", wa.ReceiveMessage)
	admin.AddRoutes(mux, login, photos, idImages, chatImages, fingerprintKey, notifier, live)
	if showDocs {
		apidocs.AddRoutes(mux, contract)
	}
	return httpx.Wrap(mux)
}

func main() {
	// On your computer the settings are in .env. On a server there is no .env,
	// and the settings are already environment variables.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		// err is left out on purpose: it can repeat a secret from the file.
		log.Fatal(".env could not be read: compare it with .env.example")
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err) // prints the message and stops the program
	}

	// This only prepares the pool. It connects when the first query runs, so the
	// server also starts while the database is down.
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg.Database)
	if err != nil {
		log.Fatal(err)
	}

	login := auth.Service{
		Pool:   pool,
		Email:  notify.Resend{URL: notify.ResendURL, APIKey: cfg.ResendAPIKey, From: cfg.EmailFrom},
		Google: auth.NewGoogle(cfg.GoogleClientIDs),
		Apple:  auth.NewApple(cfg.AppleClientIDs),
		Places: activity.OpenPlaces(cfg.LocationFile),
		Secret: cfg.JWTSecret,
	}

	photos := storage.NewBucket(storage.EUAddress(cfg.R2AccountID), cfg.R2AccessKeyID, cfg.R2SecretAccessKey, cfg.R2PhotosBucket)
	idImages := storage.NewBucket(storage.EUAddress(cfg.R2AccountID), cfg.R2AccessKeyID, cfg.R2SecretAccessKey, cfg.R2IDBucket)
	chatImages := storage.NewBucket(storage.EUAddress(cfg.R2AccountID), cfg.R2AccessKeyID, cfg.R2SecretAccessKey, cfg.R2ChatBucket)

	wa := whatsapp.Service{
		Pool: pool, Number: config.WhatsAppNumber, AppSecret: cfg.WhatsAppAppSecret, VerifyToken: cfg.WhatsAppVerifyToken,
	}

	// The scheduled jobs run next to the server, in the same program.
	notifier := notify.Service{Pool: pool, Email: login.Email, ExpoURL: notify.ExpoURL}
	go jobs.Runner{Pool: pool, Email: login.Email, Now: time.Now, Jobs: []jobs.Job{
		// These four every day at 05:00 UTC, which is 10:00 in Pakistan.
		{Name: "consent_reminder", Every: 24 * time.Hour, At: 5 * time.Hour, Run: accounts.RemindRepresentatives(notifier)},
		{Name: "document_expiry", Every: 24 * time.Hour, At: 5 * time.Hour, Run: verification.CheckDocumentExpiry(notifier)},
		// Before the reminders, so nobody is reminded of an invitation that expires today.
		{Name: "invitation_expiry", Every: 24 * time.Hour, At: 5 * time.Hour, Run: invitations.ExpireInvitations(pool, time.Now)},
		{Name: "invitation_reminders", Every: 24 * time.Hour, At: 5 * time.Hour, Run: invitations.RemindRecipients(notifier, time.Now)},
		// Every day at 22:00 UTC, which is 03:00 in Pakistan.
		{Name: "daily_recommendations", Every: 24 * time.Hour, At: 22 * time.Hour, Run: matching.RecommendDaily(pool, time.Now)},
	}}.Start(context.Background())

	log.Printf("API running on http://localhost:%s", cfg.Port)

	// ListenAndServe keeps running until something goes wrong. It then returns
	// the error, and log.Fatal prints it and stops the program.
	log.Fatal(http.ListenAndServe(":"+cfg.Port, newRouter(pool, login, photos, idImages, chatImages, cfg.ImageModelURL, cfg.IDFingerprintKey, wa, cfg.APIDocs)))
}
