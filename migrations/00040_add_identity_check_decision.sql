-- What a Verification Officer decided about an identity check (M3-02, DEC-096, DEC-097).

-- +goose Up
ALTER TABLE identity_checks
    -- Which reasons are final is in the Go code.
    ADD COLUMN reject_reason TEXT CHECK (reject_reason IN (
        'document_expired', 'document_not_accepted', 'document_unclear', 'selfie_unclear', 'selfie_mismatch',
        'details_mismatch', 'under_18', 'fake_document', 'already_used')),
    ADD COLUMN decided_by UUID REFERENCES admin_users (id),
    ADD COLUMN decided_at TIMESTAMPTZ,
    ADD COLUMN expires_on DATE, -- empty for a document that never expires
    -- Made from the document's number and a secret key. The number itself is never saved.
    ADD COLUMN number_fingerprint BYTEA,
    ADD CONSTRAINT identity_checks_decision_is_complete CHECK (
        (status = 'pending') = (decided_at IS NULL)
        AND (status = 'pending') = (decided_by IS NULL)
        AND (status = 'rejected') = (reject_reason IS NOT NULL)
        AND (status = 'approved') = (number_fingerprint IS NOT NULL)
        AND (status = 'approved' OR expires_on IS NULL));
CREATE INDEX identity_checks_number_fingerprint ON identity_checks (number_fingerprint);
CREATE INDEX identity_checks_decided_by ON identity_checks (decided_by);

-- +goose Down
-- This deletes what the officers decided. Only use it on a test database.
ALTER TABLE identity_checks
    DROP CONSTRAINT identity_checks_decision_is_complete,
    DROP COLUMN number_fingerprint,
    DROP COLUMN expires_on,
    DROP COLUMN decided_at,
    DROP COLUMN decided_by,
    DROP COLUMN reject_reason;
