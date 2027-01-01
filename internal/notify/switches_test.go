package notify

import (
	"slices"
	"testing"
)

// AC-6 and AC-7: every kind of notification, and the switch that turns it off.
func TestEachSwitchTurnsOffOnlyItsOwnNotifications(t *testing.T) {
	t.Parallel()
	all := map[string]Notification{
		"message_received":    MessageReceived,
		"invitation_received": InvitationReceived, "invitation_accepted": InvitationAccepted,
		"invitation_reminder": InvitationReminder, "consent_reminder": ConsentReminder,
		"profile_changed": ProfileChanged, "representative_waiting": RepresentativeWaiting,
		"access_changed": AccessChanged, "review_updated": ReviewUpdated, "document_expiry": DocumentExpiry,
	}

	for _, phones := range []int{1, 0} { // without a phone, it is about the emails
		pool, hafsa := hafsaWithPhones(t, phones)
		url, requests := fakeServer(t, 200, `{"data":[`+delivered+`]}`)
		service := Service{Pool: pool, ExpoURL: url, Email: Resend{URL: url}}
		for _, c := range []struct {
			name, off string
			missing   []string
		}{
			{"nothing chosen", "", nil},
			{"messages off", "notify_messages = false", []string{"message_received"}},
			{"invitations off", "notify_invitations = false", []string{"invitation_accepted", "invitation_received"}},
			{"reminders off", "notify_reminders = false", []string{"consent_reminder", "invitation_reminder"}},
			{"all off", "notify_messages = false, notify_invitations = false, notify_reminders = false",
				[]string{"consent_reminder", "invitation_accepted", "invitation_received", "invitation_reminder", "message_received"}},
		} {
			if _, err := pool.Exec(t.Context(), "UPDATE accounts SET notify_messages = true, notify_invitations = true, notify_reminders = true"); err != nil {
				t.Fatal(err)
			}
			if c.off != "" {
				if _, err := pool.Exec(t.Context(), "UPDATE accounts SET "+c.off); err != nil {
					t.Fatal(err)
				}
			}
			var missing []string
			for kind, notification := range all {
				if err := service.SendNow(hafsa, notification); err != nil {
					t.Fatal(err)
				}
				select {
				case <-requests:
				default:
					missing = append(missing, kind)
				}
			}
			slices.Sort(missing)
			if !slices.Equal(missing, c.missing) {
				t.Errorf("%d phones, %s: expected %q not to arrive, got %q", phones, c.name, c.missing, missing)
			}
		}
	}
}
