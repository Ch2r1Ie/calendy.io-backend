package user

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"backend/app"
)

func (s *Service) RemovePhoto(ctx context.Context, userID int64) (Profile, error) {
	u, err := s.currentUser(ctx, userID)
	if err != nil {
		return Profile{}, err
	}

	if err := s.profiles.SetPicture(ctx, userID, "", s.now().UTC()); err != nil {
		slog.ErrorContext(ctx, "failed to remove the user's profile photo", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Profile{}, err
	}

	s.deletePhoto(ctx, u.Picture, userID)
	u.Picture = ""
	return toProfile(u), nil
}

func (s *Service) SavePhoto(ctx context.Context, userID int64, data []byte) (Profile, error) {
	encoded, ext, contentType, err := app.ReencodeImage(data)
	if err != nil {
		slog.ErrorContext(ctx, "failed to process the uploaded profile photo", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Profile{}, err
	}

	u, err := s.currentUser(ctx, userID)
	if err != nil {
		return Profile{}, err
	}

	path := strconv.FormatInt(userID, 10) + "/" + app.RandomToken(18) + "." + ext
	url, err := s.photos.Upload(ctx, path, encoded, contentType)
	if err != nil {
		slog.ErrorContext(ctx, "failed to upload the profile photo", app.ErrAttr(err), slog.Int64("user_id", userID))

		return Profile{}, err
	}

	if err = s.profiles.SetPicture(ctx, userID, url, s.now().UTC()); err != nil {
		if derr := s.photos.Delete(ctx, path); derr != nil {
			slog.ErrorContext(ctx, "failed to clean up the uploaded photo after the profile could not be updated", app.ErrAttr(derr), slog.Int64("user_id", userID))
		}

		return Profile{}, err
	}

	s.deletePhoto(ctx, u.Picture, userID)
	u.Picture = url
	return toProfile(u), nil
}

func (s *Service) deletePhoto(ctx context.Context, picture string, userID int64) {
	if path := photoPath(picture, userID); path != "" {
		if err := s.photos.Delete(ctx, path); err != nil {
			slog.ErrorContext(ctx, "failed to delete the user's previous profile photo", app.ErrAttr(err), slog.Int64("user_id", userID))
		}
	}
}

func photoPath(picture string, userID int64) string {
	const marker = "/storage/v1/object/public/profile-photos/"
	i := strings.Index(picture, marker)
	if i < 0 {
		return ""
	}

	path := picture[i+len(marker):]
	if !strings.HasPrefix(path, strconv.FormatInt(userID, 10)+"/") || strings.ContainsAny(path, "?#") {
		return ""
	}

	return path
}
