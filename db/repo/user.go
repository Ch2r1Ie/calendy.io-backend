package repo

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
)

const (
	MinHandleLength          = 3
	MaxHandleLength          = 40
	handleFallback           = "user"
	maxHandleAttempts        = 12
	sequentialHandleAttempts = 3
	randomSuffixMin          = 1000
	randomSuffixSpan         = 9000
	handleSuffixRoom         = 10
)

var reservedHandles = map[string]bool{
	"home":         true,
	"links":        true,
	"bookings":     true,
	"availability": true,
	"teams":        true,
	"team":         true,
	"t":            true,
	"apps":         true,
	"insights":     true,
	"settings":     true,
	"login":        true,
	"signup":       true,
	"logout":       true,
	"api":          true,
	"book":         true,
	"booking":      true,
	"u":            true,
	"p":            true,
	"admin":        true,
	"help":         true,
	"support":      true,
	"about":        true,
	"pricing":      true,
	"terms":        true,
	"privacy":      true,
	"static":       true,
	"_next":        true,
	"favicon.ico":  true,
	"robots.txt":   true,
	"sitemap.xml":  true,
	"www":          true,
	"mail":         true,
	"calendy":      true,
	"events":       true,
	"icon.svg":     true,
	"404":          true,
	"500":          true,
}

type UserRepository interface {
	User(ctx context.Context, id int64) (TblUser, error)
	UserByHandle(ctx context.Context, handle string) (TblUser, error)
	FindOrCreateUserByIdentity(ctx context.Context, id Identity, now time.Time) (TblUser, error)
	UserIDByIdentity(ctx context.Context, provider, subject string) (int64, error)
	CompleteOnboarding(ctx context.Context, id int64, name, timeZone string, now time.Time) error
}

var _ UserRepository = (*Repo)(nil)

const userColumns = "users.id, users.email, users.name, users.picture, users.handle, users.headline, users.bio, users.location," +
	" users.website, users.socials, users.time_zone, users.time_format, users.week_start, users.onboarded, users.created_at, users.updated_at"

func (r *Repo) User(ctx context.Context, id int64) (TblUser, error) {
	return queryOne(ctx, r.q, scanUser, "SELECT "+userColumns+" FROM users WHERE users.id = $1", id)
}

func (r *Repo) UserByHandle(ctx context.Context, handle string) (TblUser, error) {
	return queryOne(ctx, r.q, scanUser, "SELECT "+userColumns+" FROM users WHERE lower(users.handle) = lower($1)", handle)
}

func (r *Repo) FindOrCreateUserByIdentity(ctx context.Context, id Identity, now time.Time) (TblUser, error) {
	var out TblUser
	err := r.Transaction(ctx, func(tx *Repo) error {
		u, err := tx.userByIdentity(ctx, id.Provider, id.Subject)
		if err == nil {
			out = u
			return nil
		}

		if !errors.Is(err, ErrNotFound) {
			return err
		}

		email := strings.TrimSpace(id.Email)
		if !id.EmailVerified || email == "" {
			return ErrEmailNotVerified
		}

		if _, err := tx.q.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", strings.ToLower(email)); err != nil {
			return err
		}

		u, err = tx.userByIdentity(ctx, id.Provider, id.Subject)
		if err == nil {
			out = u
			return nil
		}

		if !errors.Is(err, ErrNotFound) {
			return err
		}

		u, err = tx.userByEmail(ctx, email)
		if errors.Is(err, ErrNotFound) {
			user := TblUser{
				Email:     email,
				Name:      limitRunes(id.Name, maxUserNameRunes),
				Picture:   limitRunes(id.Picture, maxUserPictureLen),
				CreatedAt: now,
				UpdatedAt: now,
			}

			u, err = tx.addUser(ctx, user)
		}

		if err != nil {
			return err
		}

		identity := TblUserIdentity{
			UserID:    u.ID,
			Provider:  id.Provider,
			Subject:   id.Subject,
			Email:     email,
			CreatedAt: now,
		}

		if err := tx.addIdentity(ctx, identity); err != nil {
			return err
		}

		out = u
		return nil
	})

	if err != nil {
		return TblUser{}, translate(err)
	}

	return out, nil
}

func (r *Repo) CompleteOnboarding(ctx context.Context, id int64, name, timeZone string, now time.Time) error {
	return affectedOne(r.q.ExecContext(ctx,
		"UPDATE users SET name = $2, time_zone = COALESCE(NULLIF($4, ''), time_zone),"+
			" onboarded = true, updated_at = $3 WHERE id = $1",
		id, name, now, timeZone,
	))
}

func (r *Repo) UserIDByIdentity(ctx context.Context, provider, subject string) (int64, error) {
	var id int64
	err := r.q.QueryRowContext(ctx,
		"SELECT user_id FROM user_identities WHERE provider = $1 AND subject = $2", provider, subject,
	).Scan(&id)

	if err != nil {
		return 0, translate(err)
	}

	return id, nil
}

func (r *Repo) lockUser(ctx context.Context, id int64) error {
	var locked int64
	return translate(r.q.QueryRowContext(ctx, "SELECT id FROM users WHERE id = $1 FOR UPDATE", id).Scan(&locked))
}

func (r *Repo) userByIdentity(ctx context.Context, provider, subject string) (TblUser, error) {
	return queryOne(ctx, r.q, scanUser,
		"SELECT "+userColumns+" FROM user_identities JOIN users ON users.id = user_identities.user_id WHERE user_identities.provider = $1 AND user_identities.subject = $2",
		provider, subject,
	)
}

func (r *Repo) userByEmail(ctx context.Context, email string) (TblUser, error) {
	return queryOne(ctx, r.q, scanUser, "SELECT "+userColumns+" FROM users WHERE lower(users.email) = lower($1)", email)
}

func (r *Repo) addUser(ctx context.Context, u TblUser) (TblUser, error) {
	base := handleBase(u.Email)

	for attempt := 0; attempt < maxHandleAttempts; attempt++ {
		handle, err := r.freeHandle(ctx, base)
		if err != nil {
			return TblUser{}, err
		}

		if attempt >= sequentialHandleAttempts {
			handle = withSuffix(base, randomSuffixMin+rand.IntN(randomSuffixSpan))
		}

		err = r.q.QueryRowContext(ctx,
			"INSERT INTO users (email, name, picture, handle, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6)"+
				" ON CONFLICT (lower(handle)) DO NOTHING RETURNING id, handle, time_zone, time_format, week_start, socials",
			u.Email, u.Name, u.Picture, handle, u.CreatedAt, u.UpdatedAt,
		).Scan(&u.ID, &u.Handle, &u.TimeZone, &u.TimeFormat, &u.WeekStart, &u.Socials)

		if err == nil {
			return u, nil
		}

		if !errors.Is(err, sql.ErrNoRows) {
			return TblUser{}, translate(err)
		}
	}

	return TblUser{}, ErrDuplicate
}

func (r *Repo) freeHandle(ctx context.Context, base string) (string, error) {
	handles, err := queryAll(ctx, r.q, scanString,
		"SELECT handle FROM users WHERE handle LIKE $1",
		strings.TrimRight(base[:min(len(base), MaxHandleLength-handleSuffixRoom)], "-")+"%",
	)

	if err != nil {
		return "", err
	}

	taken := map[string]bool{}

	for _, h := range handles {
		taken[h] = true
	}

	if !taken[base] && !HandleIsReserved(base) {
		return base, nil
	}

	for n := 2; ; n++ {
		h := withSuffix(base, n)
		if !taken[h] && !HandleIsReserved(h) {
			return h, nil
		}
	}
}

func handleBase(email string) string {
	local := strings.ToLower(email)
	if i := strings.LastIndex(local, "@"); i >= 0 {
		local = local[:i]
	}

	var b strings.Builder
	dash := false

	for _, c := range local {
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b.WriteRune(c)
			dash = false
			continue
		}

		if !dash {
			b.WriteByte('-')
			dash = true
		}
	}

	h := strings.Trim(b.String(), "-")
	if len(h) > MaxHandleLength {
		h = strings.TrimRight(h[:MaxHandleLength], "-")
	}

	if h == "" {
		return handleFallback
	}

	if len(h) < MinHandleLength {
		h += "-" + handleFallback
	}

	return h
}

func withSuffix(base string, n int) string {
	suffix := handleSuffix(n)
	cut := base[:min(len(base), MaxHandleLength-len(suffix))]
	return strings.TrimRight(cut, "-") + suffix
}

func handleSuffix(n int) string {
	return "-" + strconv.Itoa(n)
}

func HandleIsReserved(h string) bool {
	return reservedHandles[strings.ToLower(h)]
}

func (r *Repo) addIdentity(ctx context.Context, i TblUserIdentity) error {
	_, err := r.q.ExecContext(ctx,
		"INSERT INTO user_identities (user_id, provider, subject, email, created_at) VALUES ($1, $2, $3, $4, $5)",
		i.UserID, i.Provider, i.Subject, i.Email, i.CreatedAt,
	)
	return translate(err)
}

func scanUser(s scanner, u *TblUser) error {
	return s.Scan(
		&u.ID,
		&u.Email,
		&u.Name,
		&u.Picture,
		&u.Handle,
		&u.Headline,
		&u.Bio,
		&u.Location,
		&u.Website,
		&u.Socials,
		&u.TimeZone,
		&u.TimeFormat,
		&u.WeekStart,
		&u.Onboarded,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
}

const (
	maxUserNameRunes  = 100
	maxUserPictureLen = 2048
)

func limitRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}

	return string(r[:n])
}
