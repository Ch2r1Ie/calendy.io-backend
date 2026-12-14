package user

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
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
		return Profile{}, err
	}

	s.deletePhoto(ctx, u.Picture, userID)
	u.Picture = ""
	return toProfile(u), nil
}

func (s *Service) SavePhoto(ctx context.Context, userID int64, data []byte) (Profile, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 16000000 || (format != "jpeg" && format != "png") {
		return Profile{}, &app.Err_InvalidRequest
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Profile{}, &app.Err_InvalidRequest
	}

	var encoded bytes.Buffer
	ext, contentType := "jpg", "image/jpeg"

	if format == "png" {
		ext, contentType = "png", "image/png"
		err = png.Encode(&encoded, img)
	} else {
		options := &jpeg.Options{Quality: 90}
		err = jpeg.Encode(&encoded, img, options)
	}

	if err != nil {
		return Profile{}, &app.Err_InvalidRequest
	}

	if encoded.Len() > 6_000_000 {
		return Profile{}, &app.Err_InvalidRequest
	}

	u, err := s.currentUser(ctx, userID)
	if err != nil {
		return Profile{}, err
	}

	path := strconv.FormatInt(userID, 10) + "/" + app.RandomToken(18) + "." + ext
	url, err := s.photos.Upload(ctx, path, encoded.Bytes(), contentType)
	if err != nil {
		return Profile{}, err
	}

	if err = s.profiles.SetPicture(ctx, userID, url, s.now().UTC()); err != nil {
		_ = s.photos.Delete(ctx, path)
		return Profile{}, err
	}

	s.deletePhoto(ctx, u.Picture, userID)
	u.Picture = url
	return toProfile(u), nil
}

func (s *Service) deletePhoto(ctx context.Context, picture string, userID int64) {
	if path := photoPath(picture, userID); path != "" {
		_ = s.photos.Delete(ctx, path)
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
