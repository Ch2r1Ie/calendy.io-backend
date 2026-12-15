package app

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"log/slog"
)

const maxEncodedImageBytes = 6_000_000

func ReencodeImage(data []byte) ([]byte, string, string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 16000000 || (format != "jpeg" && format != "png") {
		return nil, "", "", &Err_InvalidRequest
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		slog.ErrorContext(context.Background(), "failed to decode the uploaded image", ErrAttr(err), slog.Int("bytes", len(data)))
		return nil, "", "", &Err_InvalidRequest
	}

	var encoded bytes.Buffer
	ext, contentType := "jpg", "image/jpeg"

	if format == "png" {
		ext, contentType = "png", "image/png"
		err = png.Encode(&encoded, img)
	} else {
		err = jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 90})
	}

	if err != nil || encoded.Len() > maxEncodedImageBytes {
		return nil, "", "", &Err_InvalidRequest
	}

	return encoded.Bytes(), ext, contentType, nil
}
