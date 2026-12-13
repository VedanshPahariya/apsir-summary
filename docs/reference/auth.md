# Authentication, Devices and Offline Access

Derived from the build prompt, Section 5.

## 1. Login identifiers

- One `identifier` field. `^[6-9]\d{9}$` ⇒ phone, else username.
- Phones stored as exactly 10 digits (strip spaces, `+91`, leading `0`).
- Usernames lowercase, 3–30 chars `[a-z0-9._]`, unique.
- Failed logins always return the same `INVALID_CREDENTIALS`.

## 2. Credentials

| Credential | Form | Lifetime | Server storage | Desktop storage |
| --- | --- | --- | --- | --- |
| Access token | Sanctum, `Authorization: Bearer` | 60 min | hashed + `device_session_id` | Memory only |
| Refresh token | 64 random bytes base64url, `rt_` prefix | 90 d sliding / 365 d absolute | SHA-256 hash | OS keychain |
| Offline grant | Ed25519-signed JSON | 30 d from issue | stateless; keys in `.env` | OS keychain |
| TOTP secret | Base32, sealed to device public key | until 2FA reset | encrypted column | OS keychain |

**Refresh rotation:** every refresh returns a new token and marks the old one `rotated_at`. Rotated-token reuse ⇒ whole device session revoked, audit `REFRESH_TOKEN_REUSE`.

**Interrupted refresh:** `request_id` (UUID) with every refresh; encrypted response stored 120 s; retry with same old token + same `request_id` replays the stored response.

**EnsureDeviceActive:** rejects 401 `SESSION_REVOKED` when session revoked/expired, device revoked, or user inactive.

## 3. Offline grant payload

```json
{
  "kid": "2026-12",
  "user_id": "0193…",
  "device_id": "0193…",
  "session_id": "0193…",
  "roles": ["user"],
  "two_factor_enabled": true,
  "totp_secret_version": 3,
  "offline_unlock": "totp_on_start",
  "issued_at": "2026-12-10T09:00:00Z",
  "offline_until": "2027-01-09T09:00:00Z"
}
```

Public keys ship with the app and from `GET /auth/keys`; rotate by `kid`; old keys published 60 days.

## 4. Start-up matrix

| Situation | Server call | Result |
| --- | --- | --- |
| Online, refresh valid | `POST /auth/refresh` | tokens + grant; sync starts |
| Online, revoked, wipe false | 401 `SESSION_REVOKED` | login screen; data kept |
| Online, revoked, wipe true | 401 + `wipe: true` | local DB + keychain deleted |
| Online, deactivated | 403 `ACCOUNT_DISABLED` | app locks |
| Offline, grant valid | none | opens (TOTP first if configured) |
| Offline, grant expired | none | "Connect to continue" |

## 5. Devices

- Client generates `device_uuid` (keychain) and X25519 key pair; public key sent at login.
- `devices` unique per `(user_id, device_uuid)`; re-login revokes the previous session.
- Max `auth.max_devices_per_user` (5) active devices; beyond ⇒ 409 `DEVICE_LIMIT_REACHED` with device list.
- Users manage own devices; Super Admin can revoke any, with optional remote wipe.

## 6. Passwords

- Argon2id; min 8 chars with letters and digits.
- Change password: current password required, revokes other sessions, returns fresh tokens.
- Admin reset: temporary password, `must_change_password = true`, sessions revoked; while set, only `me`, `change-password`, `logout` allowed (403 `PASSWORD_CHANGE_REQUIRED`).
- Self-service SMS reset behind `PasswordResetChannel` (disabled `NullChannel`).
- Throttles: 5/15 min per identifier+IP; 30/hour per IP; 429 with `Retry-After`.

## 7. Two-factor (TOTP)

- Setup (password required) → pending secret, otpauth URI + SVG QR.
- Confirm with valid code → enabled; 10 single-use recovery codes shown once, hashed.
- Online verify ±1 step; `last_used_timestep` replay block.
- Login: `two_factor_required: true` + `challenge_token` (5 min, single use, device-bound); `POST /auth/2fa/challenge` finishes.
- Offline provisioning: `POST /auth/2fa/offline-secret` seals secret to device X25519 key (`crypto_box_seal`); audited.
- Disable/reset increments `totp_secret_version`; grants tell devices to discard old secrets.
