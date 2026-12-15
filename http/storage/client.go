package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"backend/http/httpx"

	"github.com/go-resty/resty/v2"
)

type Client interface {
	Upload(context.Context, string, []byte, string) (string, error)
	Delete(context.Context, string) error
	PublicURL(string) string
}

type client struct {
	base, key string
	http      *resty.Client
}

func New(base, key string) Client {
	return &client{base: strings.TrimRight(base, "/"), key: key, http: httpx.NewClient(requestTimeout)}
}

func (c *client) Upload(ctx context.Context, path string, data []byte, contentType string) (string, error) {
	err := c.request(ctx, http.MethodPost, "/storage/v1/object/"+bucket+"/"+path, bytes.NewReader(data), contentType)
	if err != nil {
		return "", err
	}

	return c.PublicURL(path), nil
}

func (c *client) Delete(ctx context.Context, path string) error {
	prefixes := deleteRequest{Prefixes: []string{path}}
	b, err := json.Marshal(prefixes)
	if err != nil {
		return err
	}

	return c.request(ctx, http.MethodDelete, "/storage/v1/object/"+bucket, bytes.NewReader(b), "application/json")
}

func (c *client) request(ctx context.Context, method, path string, body io.Reader, contentType string) error {
	call := httpx.Request{Method: method, URL: c.base + path, Bearer: c.key, Header: map[string]string{"apikey": c.key}, Body: body, ContentType: contentType}
	err := httpx.Do(ctx, c.http, call, nil)
	if status := httpx.Status(err); status != 0 {
		return fmt.Errorf("storage request failed: HTTP %d", status)
	} else if err != nil {
		return errors.New("storage request failed")
	}

	return nil
}

func (c *client) PublicURL(path string) string {
	return c.base + "/storage/v1/object/public/" + bucket + "/" + path
}
