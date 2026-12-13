---
name: auth
description: How sign-in, sessions and 2FA work in the calendy.io backend (Supabase handles sign-in and TOTP in the browser; the API verifies the Supabase JWT). Use before changing or reviewing middleware/auth.go, app/auth, http/supabase, the user_identities mapping, requireRecentMFA routes, GET /api/auth/session, or the frontend code that calls them.
---

# Auth in calendy.io

Sign-in, sign-out, token refresh and TOTP enrollment/challenges all run in the
browser through Supabase (`frontend/lib/queries/session.ts`: `authApi`,
`mfaApi`). The Go API never signs anyone in, has no cookie session and no CSRF
token. It only verifies the Supabase access token sent as
`Authorization: Bearer`. Contract: `spec/auth-supabase.txt`.

## Request flow (`middleware/auth.go`)

1. No Bearer token, or `supabase.Verify` fails (signature via JWKS, issuer,
   audience, role, expiry): 401 `1005`.
2. Token is not `aal2` and the user has a verified factor
   (`HasVerifiedFactor`, cached 1 minute per subject): the session is
   "MFA pending". `RequireAuth` answers 401 `1016`; `AllowPendingMFA` lets it
   through (only `GET /api/auth/session`).
3. The Supabase subject is mapped to a local user through `user_identities`
   with provider `supabase`. First sight: the Supabase admin API must return a
   confirmed email, then `FindOrCreateUserByIdentity` creates or links the user.
   No confirmed email: 401 `1005`.
4. Context values: `middleware.UserID`, `Subject`, `MFAPending`, `MFAVerified`.

## Step-up

`RequireRecentMFA(STEP_UP_WINDOW)` (default 10m) guards `POST /api/me/delete`.
It passes if the token is `aal2` with an MFA time inside the window, or the
user has no factor. Otherwise 403 `1012`; the frontend re-verifies through
Supabase and retries. Account delete also deletes the Supabase user
(`http/supabase` `DeleteUser`) before the local commit.

## Session route

`GET /api/auth/session` returns `{user, mfaPending, mfaMethods}`.
`mfaMethods` is `["totp"]` when the session is pending or aal2, else `[]`.

## Frontend

A `1005` response redirects to `/login`, `1016` to `/login/2fa`. Every write
uses `useMutation`, so the redirects cover every call. Components never call
`supabase()` directly; they use `authApi` and `mfaApi`.

## Where the code lives

- `main.go`: `appMiddleware.NewAuth`, `requireAuth`, `allowPendingMFA`, `requireRecentMFA`
- `middleware/auth.go`, `middleware/constant.go`
- `app/auth/`: session route only
- `http/supabase/`: `Verify`, `VerifiedEmail`, `HasVerifiedFactor`, `DeleteUser`
- `db/repo/user.go`: `UserIDByIdentity`, `FindOrCreateUserByIdentity`; table `user_identities` in `sql/schema/02_auth.sql`
- Env: `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `STEP_UP_WINDOW`; frontend `NEXT_PUBLIC_SUPABASE_URL`, `NEXT_PUBLIC_SUPABASE_ANON_KEY`

## Rules for changes

1. Never log a token or secret.
2. Every protected route uses `requireAuth`; add `requireRecentMFA` to
   destructive account routes.
3. New error codes go in `app/error.go`, the api-contract table and the specs.
4. Every POST keeps a `BodyLimit`.
