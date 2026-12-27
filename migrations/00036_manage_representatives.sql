-- A candidate invites and removes representatives, and everyone sees who changed what
-- (M2-21, DEC-047, DEC-050).

-- +goose Up

-- An invitation is a row without a person. When someone accepts it, they wait until
-- the candidate confirms.
ALTER TABLE representative_links
    DROP CONSTRAINT representative_links_status_check,
    ADD CONSTRAINT representative_links_status_check CHECK (status IN ('invited', 'waiting', 'active', 'ended')),
    ALTER COLUMN account_id DROP NOT NULL,
    ALTER COLUMN relationship DROP NOT NULL,
    ADD CONSTRAINT representative_links_person_is_known
        CHECK (status IN ('invited', 'ended') OR (account_id IS NOT NULL AND relationship IS NOT NULL));
-- Someone who waits can't manage or wait for another profile either.
DROP INDEX representative_links_one_active;
CREATE UNIQUE INDEX representative_links_one_profile ON representative_links (account_id)
    WHERE status IN ('waiting', 'active');

-- The one-time link of an invitation.
ALTER TABLE links
    DROP CONSTRAINT links_kind_check,
    ADD CONSTRAINT links_kind_check CHECK (kind IN ('consent', 'representative')),
    ADD COLUMN representative_link_id UUID REFERENCES representative_links (id),
    ADD CONSTRAINT links_invitation_is_known CHECK ((kind = 'representative') = (representative_link_id IS NOT NULL));
CREATE INDEX links_representative_link_id ON links (representative_link_id);

-- Who changed what in a profile, and when. The API only adds and reads rows. It never
-- holds the old or new answers.
CREATE TABLE profile_history (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    candidate_id UUID NOT NULL REFERENCES candidates (id),
    account_id   UUID NOT NULL REFERENCES accounts (id), -- who did it
    action       TEXT NOT NULL CHECK (action IN (
        'profile_changed', 'preferences_changed', 'photo_added', 'photo_removed', 'photos_reordered',
        'id_document_changed', 'representative_invited', 'representative_added', 'representative_removed',
        'role_changed')),
    fields       TEXT[] NOT NULL, -- the names of the answers that changed
    -- The moment of the insert, as in audit_log.
    created_at   TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX profile_history_candidate_id ON profile_history (candidate_id, created_at);
CREATE INDEX profile_history_account_id ON profile_history (account_id);

-- When we last told the candidate about a change, so they hear it once an hour at most.
ALTER TABLE candidates ADD COLUMN changes_notified_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE candidates DROP COLUMN changes_notified_at;
DROP TABLE profile_history;
-- The rest stops with an error if there are invitations, so they are never deleted by
-- accident.
ALTER TABLE links
    DROP COLUMN representative_link_id, -- also drops its index and its check
    DROP CONSTRAINT links_kind_check,
    ADD CONSTRAINT links_kind_check CHECK (kind IN ('consent'));
DROP INDEX representative_links_one_profile;
CREATE UNIQUE INDEX representative_links_one_active ON representative_links (account_id) WHERE status = 'active';
ALTER TABLE representative_links
    DROP CONSTRAINT representative_links_person_is_known,
    ALTER COLUMN account_id SET NOT NULL,
    ALTER COLUMN relationship SET NOT NULL,
    DROP CONSTRAINT representative_links_status_check,
    ADD CONSTRAINT representative_links_status_check CHECK (status IN ('active', 'ended'));
