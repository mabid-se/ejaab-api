-- name: VerifyPhone :one
-- Finds no row if the code is wrong, used or older than 30 minutes, or if the message
-- came from another number. StartPhoneCode has the same 30 minutes.
UPDATE candidates SET phone_verified_at = now()
FROM phone_codes, accounts
WHERE phone_codes.code_hash = @code_hash AND phone_codes.phone_number = @sender::text
  AND phone_codes.used_at IS NULL AND phone_codes.created_at > now() - interval '30 minutes'
  AND candidates.id = phone_codes.candidate_id AND candidates.phone_number = @sender::text
  AND accounts.id = candidates.account_id AND accounts.deleted_at IS NULL
RETURNING candidates.id;
