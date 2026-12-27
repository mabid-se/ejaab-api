// Package whatsapp receives the WhatsApp messages that prove a phone number. We only
// receive messages and never send one, so it is free (DEC-108).
package whatsapp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mabid-se/ejaab-api/internal/db"
	"github.com/mabid-se/ejaab-api/internal/httpx"
)

// madeUpNumber is the first value of config.WhatsAppNumber. It belongs to nobody.
const madeUpNumber = "15555550100"

// maxBodyBytes is the most that Meta sends in one request: 3 MB.
const maxBodyBytes = 3 << 20

// codeInMessage finds the code in a message. NewCode writes the message.
var codeInMessage = regexp.MustCompile(`Ejaab code: ([A-Z2-7]{8})`)

// Service holds our WhatsApp number and the two secrets that we share with Meta, the
// company behind WhatsApp.
type Service struct {
	Pool        *pgxpool.Pool
	Number      string // digits only, with the country code
	AppSecret   string // Meta signs every message with it
	VerifyToken string // Meta repeats it when the owner sets up the endpoint
}

// hasSecrets says whether both secrets are set. Without this check, an empty secret
// would accept messages from anyone.
func (s Service) hasSecrets() bool {
	return s.AppSecret != "" && s.VerifyToken != ""
}

// Available says whether candidates can verify their number.
func (s Service) Available() bool {
	return s.hasSecrets() && s.Number != "" && s.Number != madeUpNumber
}

// NewCode makes a code. It returns the link that opens WhatsApp with the code in a
// ready message, and the scrambled code for the database.
func (s Service) NewCode() (link string, codeHash []byte) {
	code := rand.Text()[:8] // capital letters and the digits 2 to 7
	// PathEscape writes a space as %20. WhatsApp doesn't document the + of QueryEscape.
	return "https://wa.me/" + s.Number + "?text=" + url.PathEscape("Ejaab code: "+code), s.hash([]byte(code))
}

// hash scrambles text with the app secret. Meta signs its messages in the same way.
func (s Service) hash(text []byte) []byte {
	mac := hmac.New(sha256.New, []byte(s.AppSecret))
	mac.Write(text)
	return mac.Sum(nil)
}

// CheckWebhook answers GET /api/v1/webhooks/whatsapp. Meta calls it once, when the
// owner enters our address in Meta's dashboard. A "webhook" is an endpoint that
// another company calls to tell us something.
func (s Service) CheckWebhook(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	// hmac.Equal always takes the same time, so timing gives no hints.
	if !s.hasSecrets() || query.Get("hub.mode") != "subscribe" ||
		!hmac.Equal([]byte(query.Get("hub.verify_token")), []byte(s.VerifyToken)) {
		writeNotAllowed(w)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte(query.Get("hub.challenge")))
}

// ReceiveMessage answers POST /api/v1/webhooks/whatsapp. Meta sends a message again,
// for days, until the answer is 200. So everything that Meta signed gets a 200, unless
// our database fails.
func (s Service) ReceiveMessage(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil || !s.isSigned(body, r.Header.Get("X-Hub-Signature-256")) {
		writeNotAllowed(w)
		return
	}

	// Only the parts that we use. Go ignores the rest of the JSON.
	var update struct {
		Entry []struct {
			Changes []struct {
				Value struct {
					Messages []struct {
						From string // digits without a +, or "" if Meta hides the number
						Text struct{ Body string }
					}
				}
			}
		}
	}
	if json.Unmarshal(body, &update) != nil {
		// The error is left out on purpose: it can repeat a part of the message.
		slog.Warn("WhatsApp update not understood")
		return
	}
	for _, entry := range update.Entry {
		for _, change := range entry.Changes {
			for _, message := range change.Value.Messages {
				if message.From == "" {
					slog.Warn("WhatsApp message without a phone number")
					continue
				}
				code := codeInMessage.FindStringSubmatch(message.Text.Body)
				if code == nil {
					continue
				}
				if err := s.verify(r.Context(), "+"+message.From, code[1]); err != nil {
					httpx.WriteServerError(w, "phone number not verified", err)
					return
				}
			}
		}
	}
}

// isSigned says whether Meta signed this body with our app secret.
func (s Service) isSigned(body []byte, signature string) bool {
	return s.hasSecrets() && hmac.Equal([]byte(signature), []byte("sha256="+hex.EncodeToString(s.hash(body))))
}

// verify marks the sender's number as verified if the code is right. If it isn't,
// nothing happens and there is no error.
func (s Service) verify(ctx context.Context, sender, code string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := db.New(tx)
		candidateID, err := queries.VerifyPhone(ctx, db.VerifyPhoneParams{CodeHash: s.hash([]byte(code)), Sender: sender})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return queries.CancelPhoneCodes(ctx, candidateID) // a code works once
	})
}

func writeNotAllowed(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusForbidden, "Not allowed.")
}
