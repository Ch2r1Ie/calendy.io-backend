package user

import (
	"errors"
	"io"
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

func (h *Handler) CompleteOnboarding(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	var req OnboardingRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	if err := h.svc.CompleteOnboarding(ctx, userID, req); err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(struct{}{}))
}

func (h *Handler) Profile(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	resp, err := h.svc.Profile(ctx, userID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) SaveProfile(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	var req ProfileRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.SaveProfile(ctx, userID, req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Delete(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	var req DeleteRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	if err := h.svc.Delete(ctx, userID, middleware.Subject(c), req); err != nil {
		if errors.Is(err, &app.Err_StripeConnected) ||
			errors.Is(err, &app.Err_UnsettledPayments) {
			return c.JSON(http.StatusConflict, app.NewErrorResponse(err))
		}
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(struct{}{}))
}

func (h *Handler) SavePhoto(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	data, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	profile, err := h.svc.SavePhoto(ctx, userID, data)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(profile))
}

func (h *Handler) RemovePhoto(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	profile, err := h.svc.RemovePhoto(ctx, userID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(profile))
}
