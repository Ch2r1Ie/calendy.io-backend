package calendar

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

func (h *Handler) List(c echo.Context) error {
	resp, err := h.svc.List(c.Request().Context(), middleware.UserID(c))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Busy(c echo.Context) error {
	var req BusyBlocksRequest

	if err := (&echo.DefaultBinder{}).BindQueryParams(c, &req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.BusyBlocks(c.Request().Context(), middleware.UserID(c), req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Start(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")

	var req StartRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	url, cookie, err := h.svc.Start(c.Request().Context(), middleware.UserID(c), c.Param("provider"), req.ReturnTo)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	if cookie != nil {
		c.SetCookie(cookie)
	}

	resp := StartResponse{URL: url}
	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Callback(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")

	id := c.Param("provider")
	var oauthValue string

	if cookie, err := c.Cookie(h.svc.CookieName(id)); err == nil {
		oauthValue = cookie.Value
	}

	callback := CallbackRequest{
		Code:          c.QueryParam("code"),
		State:         c.QueryParam("state"),
		ProviderError: c.QueryParam("error"),
		OAuthCookie:   oauthValue,
	}

	location, cleared, err := h.svc.Callback(c.Request().Context(), id, callback)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	if cleared != nil {
		c.SetCookie(cleared)
	}

	return c.Redirect(http.StatusFound, location)
}

func (h *Handler) Adopt(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")

	var req AdoptRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	connected, err := h.svc.Adopt(c.Request().Context(), middleware.UserID(c), c.Param("provider"), req.RefreshToken)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(AdoptResponse{Connected: connected}))
}

func (h *Handler) SaveCalendars(c echo.Context) error {
	var req SaveCalendarsRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.SaveCalendars(c.Request().Context(), middleware.UserID(c), c.Param("provider"), req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Refresh(c echo.Context) error {
	resp, err := h.svc.Refresh(c.Request().Context(), middleware.UserID(c), c.Param("provider"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Disconnect(c echo.Context) error {
	if err := h.svc.Disconnect(c.Request().Context(), middleware.UserID(c), c.Param("provider")); err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(struct{}{}))
}
