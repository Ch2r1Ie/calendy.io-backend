package integration

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"backend/app"
	"backend/db/repo"
	"backend/http/httpx"
	"backend/http/integrations"
)

var meetingLocks [64]sync.Mutex

func meetingLock(userID int64) *sync.Mutex {
	return &meetingLocks[uint64(userID)%uint64(len(meetingLocks))]
}

func (s *Service) VideoReady(ctx context.Context, userID int64, provider string) (bool, error) {
	if provider == providerLiveKit {
		return true, nil
	}

	if !isMeetingProvider(provider) || !s.configured(provider) {
		return false, nil
	}

	row, err := s.repo.IntegrationConnection(ctx, userID, provider)
	if errors.Is(err, repo.ErrNotFound) {
		return false, nil
	}

	if err != nil {
		slog.ErrorContext(ctx, "failed to check whether the user's video provider is connected", app.ErrAttr(err), slog.Int64("user_id", userID), slog.String("provider", provider))

		return false, err
	}

	return row.Status == statusConnected, nil
}

func (s *Service) meetingToken(ctx context.Context, userID int64, provider string) (integrations.MeetingClient, integrations.Grant, error) {
	client, ok := s.providers[provider].(integrations.MeetingClient)
	if !ok {
		return nil, integrations.Grant{}, &app.Err_NotFound
	}

	row, err := s.repo.IntegrationConnection(ctx, userID, provider)
	if err != nil {
		return nil, integrations.Grant{}, mapError(err)
	}

	if row.Status != statusConnected {
		return nil, integrations.Grant{}, &app.Err_Conflict
	}

	raw, err := app.Decrypt(s.tokenKey, row.CredentialsEnc)
	if err != nil {
		slog.ErrorContext(ctx, "failed to decrypt the user's video provider credentials", app.ErrAttr(err), slog.Int64("user_id", userID), slog.String("provider", provider))

		return nil, integrations.Grant{}, err
	}

	var grant integrations.Grant

	if json.Unmarshal(raw, &grant) != nil {
		return nil, integrations.Grant{}, &app.Err_Technical
	}

	if grant.AccessToken != "" && !grant.Expiry.IsZero() && s.now().Add(time.Minute).Before(grant.Expiry) {
		return client, grant, nil
	}

	grant, err = client.Refresh(ctx, grant)
	if errors.Is(err, httpx.ErrUnauthorized) {
		if serr := s.repo.SetIntegrationStatus(ctx, userID, provider, statusReconnect, s.now().UTC()); serr != nil {
			slog.ErrorContext(ctx, "failed to mark the video provider as needing reconnect", app.ErrAttr(serr), slog.Int64("user_id", userID), slog.String("provider", provider))
		}

		return nil, integrations.Grant{}, &app.Err_CalendarAuth
	}

	if err != nil {
		return nil, integrations.Grant{}, mapError(err)
	}

	encrypted, err := s.seal(grant)
	if err != nil {
		return nil, integrations.Grant{}, err
	}

	if err := s.repo.UpdateIntegrationCredentials(ctx, userID, provider, encrypted, s.now().UTC()); err != nil {
		return nil, integrations.Grant{}, mapError(err)
	}

	return client, grant, nil
}

func (s *Service) CreateMeeting(ctx context.Context, bookingID, userID int64, provider, title, notes string, start, end time.Time) (string, error) {
	if !isMeetingProvider(provider) {
		return "", &app.Err_InvalidRequest
	}

	lock := meetingLock(userID)
	lock.Lock()
	defer lock.Unlock()
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	client, grant, err := s.meetingToken(ctx, userID, provider)
	if err != nil {
		return "", err
	}

	meeting := integrations.Meeting{Title: title, Start: start, End: end, Notes: notes}
	created, err := client.CreateMeeting(ctx, grant.AccessToken, meeting)
	if err != nil {
		return "", mapError(err)
	}

	record := repo.IntegrationMeeting{BookingID: bookingID, UserID: userID, Provider: provider, MeetingID: created.ID}
	err = s.repo.AddIntegrationMeeting(ctx, record)
	if err != nil {
		slog.ErrorContext(ctx, "integration: save meeting failed", slog.String("provider", provider), slog.Int64("booking_id", bookingID), slog.String("error", err.Error()))

		if derr := client.DeleteMeeting(ctx, grant.AccessToken, created.ID); derr != nil {
			slog.ErrorContext(ctx, "integration: remove orphan meeting failed", slog.String("provider", provider), slog.Int64("booking_id", bookingID), slog.String("error", derr.Error()))
		}

		return "", mapError(err)
	}

	return created.URL, nil
}

func noRemoteMeeting(err error) bool {
	return errors.Is(err, repo.ErrNotFound) ||
		errors.Is(err, &app.Err_NotFound) ||
		errors.Is(err, &app.Err_Conflict) ||
		errors.Is(err, &app.Err_CalendarAuth)
}

func (s *Service) RemoveMeetings(ctx context.Context, bookingID int64) error {
	rows, err := s.repo.IntegrationMeetings(ctx, bookingID)
	if err != nil {
		slog.ErrorContext(ctx, "failed to load the booking's video meetings to remove", app.ErrAttr(err), slog.Int64("booking_id", bookingID))

		return err
	}

	var failed bool

	for _, row := range rows {
		lock := meetingLock(row.UserID)
		lock.Lock()
		c, grant, e := s.meetingToken(ctx, row.UserID, row.Provider)
		if e == nil {
			e = c.DeleteMeeting(ctx, grant.AccessToken, row.MeetingID)
		}

		if noRemoteMeeting(e) {
			e = nil
		}

		if e == nil {
			e = s.repo.DeleteIntegrationMeeting(ctx, bookingID, row.Provider)
		}

		lock.Unlock()

		if e != nil {
			failed = true
		}
	}

	if failed {
		return &app.Err_Technical
	}

	return nil
}
