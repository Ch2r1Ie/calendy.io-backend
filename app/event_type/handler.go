package event_type

import (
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

func (h *Handler) List(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	resp, err := h.svc.List(ctx, userID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Create(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	var req CreateRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.Create(ctx, userID, req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Update(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	id, ok := app.IDParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	var req UpdateRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.Update(ctx, userID, id, req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) SetHidden(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	id, ok := app.IDParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	var req HiddenRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.SetHidden(ctx, userID, id, req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Duplicate(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	id, ok := app.IDParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.Duplicate(ctx, userID, id)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Delete(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	id, ok := app.IDParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	if err := h.svc.Delete(ctx, userID, id); err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(struct{}{}))
}

func (h *Handler) UploadCheckoutImage(c echo.Context) error {
	data, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.SaveCheckoutImage(c.Request().Context(), middleware.UserID(c), data)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}
