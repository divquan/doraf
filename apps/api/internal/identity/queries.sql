-- name: CreateSession :exec
INSERT INTO session (agent_id, internal_user_id, token_fingerprint,
  authentication_strength, authenticated_at, step_up_at, expires_at)
VALUES (sqlc.narg(agent_id), sqlc.narg(internal_user_id), sqlc.arg(token_fingerprint),
  sqlc.arg(authentication_strength), now(),
  CASE WHEN sqlc.narg(internal_user_id)::uuid IS NOT NULL THEN now() END,
  sqlc.arg(expires_at));

-- name: GetStaffSession :one
SELECT s.id AS session_id, s.authentication_strength, u.id, u.display_name, u.role
FROM session s
JOIN internal_user u ON u.id = s.internal_user_id
WHERE s.token_fingerprint = $1 AND s.revoked_at IS NULL AND s.expires_at > now()
  AND u.status = 'ACTIVE';

-- name: GetAgentSession :one
SELECT s.id AS session_id, a.id, a.tenant_id, a.name, a.phone_mask, a.status
FROM session s
JOIN agent a ON a.id = s.agent_id
WHERE s.token_fingerprint = $1 AND s.revoked_at IS NULL AND s.expires_at > now();

-- name: RevokeSession :exec
UPDATE session SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL;

-- name: LockInternalUsers :exec
LOCK TABLE internal_user IN SHARE ROW EXCLUSIVE MODE;

-- name: HasInternalUsers :one
SELECT EXISTS (SELECT FROM internal_user);

-- name: CreateInternalUser :one
INSERT INTO internal_user (display_name, role, updated_at)
VALUES ($1, $2, now())
RETURNING id;

-- name: LockActiveInternalUser :one
SELECT id FROM internal_user WHERE id = $1 AND status = 'ACTIVE' FOR UPDATE;

-- name: ReplaceEnrollmentToken :exec
UPDATE internal_enrollment_token SET consumed_at = now()
WHERE internal_user_id = $1 AND consumed_at IS NULL;

-- name: CreateEnrollmentToken :exec
INSERT INTO internal_enrollment_token (internal_user_id, created_by_internal_user_id,
  token_fingerprint, expires_at)
VALUES (sqlc.arg(internal_user_id), sqlc.narg(created_by), sqlc.arg(token_fingerprint),
  sqlc.arg(expires_at));

-- name: GetEnrollment :one
-- Only the first administrator, whom nobody invited, can have a plain hash.
SELECT t.id AS token_id, u.id AS user_id, u.display_name
FROM internal_enrollment_token t
JOIN internal_user u ON u.id = t.internal_user_id
WHERE (t.token_fingerprint = sqlc.arg(fingerprint) OR
    t.created_by_internal_user_id IS NULL AND t.token_fingerprint = sqlc.arg(bootstrap_hash))
  AND t.consumed_at IS NULL AND t.expires_at > now() AND u.status = 'ACTIVE';

-- name: ListPasskeys :many
SELECT credential_id AS id, transports
FROM internal_credential
WHERE internal_user_id = $1 AND revoked_at IS NULL
ORDER BY created_at;

-- name: CreateRegistrationCeremony :one
INSERT INTO internal_auth_ceremony (type, internal_user_id, enrollment_token_id,
  challenge, credential_name, expires_at)
VALUES ('PASSKEY_REGISTRATION', sqlc.arg(user_id)::uuid, sqlc.arg(token_id)::uuid,
  sqlc.arg(challenge), sqlc.arg(credential_name)::text, sqlc.arg(expires_at))
RETURNING id;

-- name: CreateAuthenticationCeremony :one
INSERT INTO internal_auth_ceremony (type, challenge, expires_at)
VALUES ('PASSKEY_AUTHENTICATION', $1, $2)
RETURNING id;

-- name: GetRegistrationCeremony :one
SELECT c.challenge, c.credential_name::text AS credential_name, u.id AS user_id, u.role,
  t.id AS token_id
FROM internal_auth_ceremony c
JOIN internal_enrollment_token t ON t.id = c.enrollment_token_id
JOIN internal_user u ON u.id = c.internal_user_id
WHERE c.id = $1 AND c.type = 'PASSKEY_REGISTRATION' AND c.consumed_at IS NULL
  AND c.expires_at > now() AND c.attempt_count < 5 AND t.consumed_at IS NULL
  AND t.expires_at > now() AND u.status = 'ACTIVE';

-- name: GetAuthenticationCeremony :one
SELECT ceremony.challenge, k.id AS passkey_id, k.public_key, k.counter,
  u.id AS user_id, u.display_name, u.role
FROM internal_auth_ceremony ceremony
JOIN internal_credential k ON k.credential_id = sqlc.arg(credential_id)
JOIN internal_user u ON u.id = k.internal_user_id
WHERE ceremony.id = $1 AND ceremony.type = 'PASSKEY_AUTHENTICATION'
  AND ceremony.consumed_at IS NULL AND ceremony.expires_at > now()
  AND ceremony.attempt_count < 5 AND k.revoked_at IS NULL AND u.status = 'ACTIVE';

-- name: FailCeremony :exec
UPDATE internal_auth_ceremony SET attempt_count = attempt_count + 1
WHERE id = $1 AND consumed_at IS NULL AND attempt_count < 5;

-- name: ConsumeCeremony :execrows
UPDATE internal_auth_ceremony SET consumed_at = now()
WHERE id = $1 AND consumed_at IS NULL AND expires_at > now() AND attempt_count < 5;

-- name: ConsumeEnrollmentToken :execrows
UPDATE internal_enrollment_token SET consumed_at = now()
WHERE id = $1 AND consumed_at IS NULL AND expires_at > now();

-- name: CreatePasskey :one
INSERT INTO internal_credential (internal_user_id, name, credential_id, public_key,
  counter, transports, device_type, backed_up, aaguid, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
RETURNING id;

-- name: UsePasskey :execrows
UPDATE internal_credential
SET counter = $2, backed_up = $3, last_used_at = now(), updated_at = now()
WHERE id = $1 AND revoked_at IS NULL;
