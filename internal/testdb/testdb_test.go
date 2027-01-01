package testdb

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTestsRefuseADatabaseOnAnotherComputer(t *testing.T) {
	for address, want := range map[string]bool{
		"postgresql://u:p@localhost:5432/ejaab_test":                 true,
		"postgresql://u:p@ep-example.neon.tech/ejaab":                false,
		"postgresql://u:p@localhost:5432,ep-example.neon.tech/ejaab": false,
	} {
		cfg, err := pgxpool.ParseConfig(address)
		if err != nil {
			t.Fatal(err)
		}
		if got := isLocal(cfg); got != want {
			t.Errorf("isLocal(%s): expected %v, got %v", address, want, got)
		}
	}
}

// Only this test checks that every migration can be undone. If every test did it,
// Postgres would get so busy that other tests fail.
func TestMigrationsRunUpDownAndUpAgain(t *testing.T) {
	_, migrations := newSchema(t)
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.DownTo(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// M6-01: people who connected before there were chats get one chat for each pair.
func TestExistingConnectionsGetAChat(t *testing.T) {
	pool, migrations := newSchema(t)
	if _, err := migrations.UpTo(t.Context(), 63); err != nil {
		t.Fatal(err)
	}
	// Ali and Hafsa connected twice, once from each side.
	_, err := pool.Exec(t.Context(), `
		WITH people AS (
			INSERT INTO candidates (first_name, gender, date_of_birth)
			VALUES ('Ali', 'male', '2000-01-01'), ('Hafsa', 'female', '2000-01-01') RETURNING id, first_name
		), account AS (
			INSERT INTO accounts (email) VALUES ('ali@example.com') RETURNING id
		), invited AS (
			INSERT INTO invitations (sender_id, recipient_id, account_id, status, answered_at)
			SELECT one.id, other.id, account.id, 'accepted', now()
			FROM people AS one JOIN people AS other ON other.id <> one.id, account
			RETURNING id, sender_id, recipient_id
		)
		INSERT INTO connections (invitation_id, sender_id, recipient_id, ended_at)
		SELECT id, sender_id, recipient_id, CASE WHEN sender_id < recipient_id THEN now() END FROM invited`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	var chats int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM chats").Scan(&chats); err != nil || chats != 1 {
		t.Errorf("expected one chat, got %d %v", chats, err)
	}
}
