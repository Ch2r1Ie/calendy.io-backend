package auth

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"backend/app"
	"backend/middleware"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Session(c echo.Context) error {
	ctx := c.Request().Context()

	resp, err := h.svc.Session(
		ctx,
		middleware.UserID(c),
		middleware.MFAPending(c),
		middleware.MFAVerified(c))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}
