package auth

import (
	"context"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"backend/db/repo"
)

type Service struct {
	users repo.UserRepository
}

func NewService(
	users repo.UserRepository,
) *Service {
	return &Service{
		users: users,
	}
}

func (s *Service) Session(ctx context.Context, userID int64, pending, verified bool) (SessionResponse, error) {
	u, err := s.users.User(ctx, userID)
	if err != nil {
		return SessionResponse{}, err
	}

	methods := []string{}

	if pending || verified {
		methods = append(methods, methodTOTP)
	}

	user := User{
		ID:         strconv.FormatInt(u.ID, 10),
		Name:       u.Name,
		Email:      u.Email,
		Initials:   initials(u.Name, u.Email),
		Picture:    u.Picture,
		Handle:     u.Handle,
		TimeZone:   u.TimeZone,
		TimeFormat: u.TimeFormat,
		WeekStart:  u.WeekStart,
		Onboarded:  u.OnboardedAt != nil,
	}

	return SessionResponse{User: user, MFAPending: pending, MFAMethods: methods}, nil
}

func initials(name, email string) string {
	for _, s := range []string{
		strings.TrimSpace(name),
		strings.TrimSpace(email),
	} {
		if r, _ := utf8.DecodeRuneInString(s); s != "" && r != utf8.RuneError {
			return string(unicode.ToUpper(r))
		}
	}

	return ""
}
