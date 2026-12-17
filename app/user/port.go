package user

import "context"

type accountDeleter interface {
	DeleteUser(ctx context.Context, userID string) error
}

type photoStorage interface {
	Upload(context.Context, string, []byte, string) (string, error)
	Delete(context.Context, string) error
}
