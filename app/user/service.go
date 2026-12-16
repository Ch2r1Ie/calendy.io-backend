package user

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"backend/app"
	"backend/db/repo"
)

type Service struct {
	users    repo.UserRepository
	profiles repo.ProfileRepository
	accounts accountDeleter
	photos   photoStorage
	now      func() time.Time
}

type accountDeleter interface {
	DeleteUser(ctx context.Context, userID string) error
}

type photoStorage interface {
	Upload(context.Context, string, []byte, string) (string, error)
	Delete(context.Context, string) error
}

func NewService(users repo.UserRepository, profiles repo.ProfileRepository, accounts accountDeleter, photos photoStorage, now func() time.Time) *Service {
	return &Service{users: users, profiles: profiles, accounts: accounts, photos: photos, now: now}
}

func (s *Service) CompleteOnboarding(ctx context.Context, userID int64, req OnboardingRequest) error {

	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > maxNameRunes {
		return &app.Err_InvalidRequest
	}

	timeZone := strings.TrimSpace(req.TimeZone)
	if timeZone != "" && !app.ValidTimeZone(timeZone) {
		return &app.Err_InvalidRequest
	}

	err := s.users.CompleteOnboarding(ctx, userID, name, timeZone, s.now().UTC())
	if errors.Is(err, repo.ErrNotFound) {
		return &app.Err_NotFound
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to complete the user's onboarding", app.ErrAttr(err), slog.Int64("user_id", userID))
	}

	return err
}

func (s *Service) Profile(ctx context.Context, userID int64) (Profile, error) {
	u, err := s.currentUser(ctx, userID)
	if err != nil {
		return Profile{}, err
	}

	return toProfile(u), nil
}

func (s *Service) SaveProfile(ctx context.Context, userID int64, req ProfileRequest) (Profile, error) {
	u, err := s.currentUser(ctx, userID)
	if err != nil {
		return Profile{}, err
	}

	next, err := cleanProfile(req)
	if err != nil {
		return Profile{}, err
	}

	next.ID = u.ID

	err = s.profiles.SaveProfile(ctx, next, s.now().UTC())

	switch {
	case errors.Is(err, repo.ErrDuplicate):
		return Profile{}, &app.Err_HandleTaken
	case errors.Is(err, repo.ErrNotFound):
		return Profile{}, &app.Err_NotFound
	case err != nil:

		slog.ErrorContext(
			ctx, "failed to save the user's profile",
			app.ErrAttr(err),
			slog.Int64("user_id", userID),
		)

		return Profile{}, err
	}

	next.Email = u.Email
	next.Picture = u.Picture

	return toProfile(next), nil
}

func (s *Service) Delete(ctx context.Context, userID int64, subject string, req DeleteRequest) error {

	u, err := s.currentUser(ctx, userID)
	if err != nil {
		return err
	}

	if strings.ToLower(strings.TrimSpace(req.Confirm)) != u.Handle {
		return &app.Err_InvalidRequest
	}

	err = s.profiles.DeleteUser(ctx, userID, func(ctx context.Context) error {
		sctx, cancel := context.WithTimeout(ctx, accountDeleteTimeout)
		defer cancel()
		return s.accounts.DeleteUser(sctx, subject)
	})

	switch {
	case errors.Is(err, repo.ErrStripeConnected):
		return &app.Err_StripeConnected
	case errors.Is(err, repo.ErrUnsettledPayments):
		return &app.Err_UnsettledPayments
	case errors.Is(err, repo.ErrNotFound):
		return &app.Err_NotFound
	case err != nil:
		slog.ErrorContext(ctx, "failed to delete the user's account", app.ErrAttr(err), slog.Int64("user_id", userID))

		return err
	}

	slog.InfoContext(ctx, "user.deleted", slog.Int64("user_id", userID))

	s.deletePhoto(ctx, u.Picture, userID)
	return nil
}

func (s *Service) currentUser(ctx context.Context, userID int64) (repo.TblUser, error) {
	u, err := s.users.User(ctx, userID)
	if errors.Is(err, repo.ErrNotFound) {
		return repo.TblUser{}, &app.Err_NotFound
	}

	if err != nil {

		slog.ErrorContext(
			ctx, "failed to load the signed-in user",
			app.ErrAttr(err),
			slog.Int64("user_id", userID),
		)
	}

	return u, err
}

func cleanProfile(req ProfileRequest) (repo.TblUser, error) {
	u := repo.TblUser{
		Name:       strings.TrimSpace(req.Name),
		Handle:     strings.ToLower(strings.TrimSpace(req.Handle)),
		Headline:   strings.TrimSpace(req.Headline),
		Bio:        strings.TrimSpace(req.Bio),
		Location:   strings.TrimSpace(req.Location),
		Website:    strings.TrimSpace(req.Website),
		TimeZone:   strings.TrimSpace(req.TimeZone),
		TimeFormat: req.TimeFormat,
		WeekStart:  req.WeekStart,
	}

	if u.Name == "" || utf8.RuneCountInString(u.Name) > maxNameRunes ||
		utf8.RuneCountInString(u.Headline) > maxHeadlineRunes ||
		utf8.RuneCountInString(u.Bio) > maxBioRunes ||
		utf8.RuneCountInString(u.Location) > maxLocationRunes ||
		(u.Website != "" && !validURL(u.Website, nil)) ||
		!app.ValidTimeZone(u.TimeZone) || !timeFormats[u.TimeFormat] || !weekStarts[u.WeekStart] {
		return repo.TblUser{}, &app.Err_InvalidRequest
	}

	if !validHandle(u.Handle) {
		return repo.TblUser{}, &app.Err_InvalidRequest
	}

	if repo.HandleIsReserved(u.Handle) {
		return repo.TblUser{}, &app.Err_HandleTaken
	}

	socials, err := cleanSocials(req.Socials)
	if err != nil {
		return repo.TblUser{}, err
	}

	u.Socials, err = json.Marshal(socials)
	if err != nil {
		return repo.TblUser{}, err
	}

	return u, nil
}

func cleanSocials(in []Social) ([]Social, error) {
	if len(in) > maxSocials {
		return nil, &app.Err_InvalidRequest
	}

	out := make([]Social, 0, len(in))
	seen := map[string]bool{}

	for _, l := range in {
		hosts, ok := socialHosts[l.Type]
		link := strings.TrimSpace(l.URL)
		if !ok || seen[l.Type] || !validURL(link, hosts) {
			return nil, &app.Err_InvalidRequest
		}

		seen[l.Type] = true
		out = append(out, Social{Type: l.Type, URL: link})
	}

	return out, nil
}

func validHandle(h string) bool {
	return len(h) >= repo.MinHandleLength && len(h) <= repo.MaxHandleLength && handlePattern.MatchString(h)
}

func validURL(raw string, hosts []string) bool {
	if raw == "" || utf8.RuneCountInString(raw) > maxURLRunes {
		return false
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}

	if hosts == nil {
		return u.Scheme == "http" || u.Scheme == "https"
	}

	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	return u.Scheme == "https" && slices.Contains(hosts, host) && strings.Trim(u.Path, "/") != ""
}

func toProfile(u repo.TblUser) Profile {
	socials := []Social{}

	if len(u.Socials) > 0 {
		if err := json.Unmarshal(u.Socials, &socials); err != nil || socials == nil {
			socials = []Social{}
		}
	}

	timeZone := u.TimeZone
	if timeZone == "" {
		timeZone = defaultTimeZone
	}

	return Profile{
		Name:       u.Name,
		Email:      u.Email,
		Picture:    u.Picture,
		Handle:     u.Handle,
		Headline:   u.Headline,
		Bio:        u.Bio,
		Location:   u.Location,
		Website:    u.Website,
		Socials:    socials,
		TimeZone:   timeZone,
		TimeFormat: u.TimeFormat,
		WeekStart:  u.WeekStart,
	}
}
