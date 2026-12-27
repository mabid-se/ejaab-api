-- What each representative may do. A role gives the first list, and the candidate can
-- adjust it (M2-20, DEC-046, DEC-036).

-- +goose Up
ALTER TABLE representative_links ADD COLUMN permissions TEXT[];

-- The representatives of today get the list of their role.
UPDATE representative_links SET permissions = CASE role
    WHEN 'full_manager' THEN ARRAY['edit_profile', 'upload_photos', 'browse', 'shortlist',
        'send_invitations', 'send_messages', 'read_conversations']
    WHEN 'assistant' THEN ARRAY['browse', 'shortlist']
    ELSE ARRAY['read_conversations'] END;

-- There is no default, so new code can't forget to choose. <@ means that every value
-- on the left is also on the right, and @> the other way round.
ALTER TABLE representative_links
    ALTER COLUMN permissions SET NOT NULL,
    ADD CONSTRAINT representative_links_known_permissions CHECK (permissions <@ ARRAY[
        'edit_profile', 'upload_photos', 'browse', 'shortlist',
        'send_invitations', 'send_messages', 'read_conversations']),
    ADD CONSTRAINT representative_links_send_needs_read
        CHECK (NOT permissions @> ARRAY['send_messages'] OR permissions @> ARRAY['read_conversations']),
    ADD CONSTRAINT representative_links_wali_only_reads
        CHECK (role <> 'wali' OR permissions = ARRAY['read_conversations']);

-- +goose Down
ALTER TABLE representative_links DROP COLUMN permissions;
