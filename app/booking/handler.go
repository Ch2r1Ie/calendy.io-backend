package booking

import (
	"io"
	"net/http"
	"strconv"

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

func idParam(c echo.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	return id, err == nil
}

func respond(c echo.Context, resp any, err error) error {
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}
	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) List(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	var req ListRequest
	if err := (&echo.DefaultBinder{}).BindQueryParams(c, &req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.List(ctx, userID, req)
	return respond(c, resp, err)
}

func (h *Handler) Range(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	var req RangeRequest
	if err := (&echo.DefaultBinder{}).BindQueryParams(c, &req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.Range(ctx, userID, req)
	return respond(c, resp, err)
}

func (h *Handler) Cancel(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	id, ok := idParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}
	var req ReasonRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.Cancel(ctx, userID, id, req)
	return respond(c, resp, err)
}

func (h *Handler) Confirm(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	id, ok := idParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.Confirm(ctx, userID, id)
	return respond(c, resp, err)
}

func (h *Handler) Decline(c echo.Context) error {
	ctx := c.Request().Context()
	userID := middleware.UserID(c)

	id, ok := idParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}
	var req ReasonRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.Decline(ctx, userID, id, req)
	return respond(c, resp, err)
}

func (h *Handler) GuestBooking(c echo.Context) error {
	ctx := c.Request().Context()

	resp, err := h.svc.GuestBooking(ctx, c.Param("uid"))
	return respond(c, resp, err)
}

func (h *Handler) GuestCancel(c echo.Context) error {
	ctx := c.Request().Context()

	var req ReasonRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.GuestCancel(ctx, c.Param("uid"), req)
	return respond(c, resp, err)
}

func (h *Handler) PublicUser(c echo.Context) error {
	resp, err := h.svc.PublicUser(c.Request().Context(), c.Param("handle"))
	return respond(c, resp, err)
}

func (h *Handler) PublicUserLink(c echo.Context) error {
	resp, err := h.svc.PublicUserLink(c.Request().Context(), c.Param("handle"), c.Param("link"))
	return respond(c, resp, err)
}

func (h *Handler) UserSlots(c echo.Context) error {
	ctx := c.Request().Context()

	var req SlotsRequest
	if err := (&echo.DefaultBinder{}).BindQueryParams(c, &req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.UserSlots(ctx, c.Param("handle"), c.Param("link"), req)
	return respond(c, resp, err)
}

func (h *Handler) BookUser(c echo.Context) error {
	ctx := c.Request().Context()

	var req BookRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.BookUser(ctx, c.Param("handle"), c.Param("link"), req)
	return respond(c, resp, err)
}

func (h *Handler) StripeWebhook(c echo.Context) error {
	payload, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	rejected, err := h.svc.Webhook(c.Request().Context(), payload, c.Request().Header.Get("Stripe-Signature"))
	if rejected {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(err))
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(struct{}{}))
}
