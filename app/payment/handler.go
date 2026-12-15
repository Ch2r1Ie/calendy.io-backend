package payment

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

func (h *Handler) History(c echo.Context) error {
	var req HistoryRequest

	if err := (&echo.DefaultBinder{}).BindQueryParams(c, &req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.History(c.Request().Context(), middleware.UserID(c), req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}
