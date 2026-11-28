package authentication

import (
	"context"
	"errors"
	"net/http"
	"time"

	"TMC_MVP/internal/delivery/api/dto"
	"TMC_MVP/internal/delivery/api/response"
	"TMC_MVP/internal/delivery/api/request"
	"TMC_MVP/internal/domain/fault"
	um "TMC_MVP/internal/usecase/usermanagement/model"

	"github.com/gin-gonic/gin"
)

type UseCases interface {
	Login(context.Context, um.Login, um.Metadata) (um.SessionResult, error)
	Refresh(context.Context, string, um.Metadata) (um.SessionResult, error)
	Logout(context.Context, string, um.Metadata) error
}
type CSRFSigner interface { SignCSRF(string) (string, error) }
type Handler struct { useCases UseCases; csrf CSRFSigner }
func New(useCases UseCases, csrf CSRFSigner) *Handler {
	return &Handler{useCases: useCases, csrf: csrf}
}
func (h *Handler) write(c *gin.Context, result um.SessionResult) {
	csrf, err := h.csrf.SignCSRF(result.RefreshToken)
	if err != nil { response.Error(c, err); return }
	http.SetCookie(c.Writer, &http.Cookie{Name: "refresh_token", Value: result.RefreshToken, Path: "/api/v1/auth",
		MaxAge: 604800, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.SetCookie(c.Writer, &http.Cookie{Name: "csrf_token", Value: csrf, Path: "/",
		MaxAge: 604800, Secure: true, SameSite: http.SameSiteLaxMode})
	c.Header("X-CSRF-Token", csrf)
	c.JSON(http.StatusOK, dto.TokenResponse{AccessToken: result.AccessToken, TokenType: "Bearer", ExpiresIn: result.ExpiresIn})
}
func clearSession(c *gin.Context) {
	for _, name := range []string{"refresh_token", "csrf_token"} {
		path := "/api/v1/auth"
		if name == "csrf_token" { path = "/" }
		http.SetCookie(c.Writer, &http.Cookie{Name: name, Path: path, MaxAge: -1, Expires: time.Unix(1, 0),
			Secure: true, HttpOnly: name == "refresh_token", SameSite: http.SameSiteLaxMode})
	}
}
func (h *Handler) Login(c *gin.Context) {
	var input dto.LoginRequest
	if !request.ReadJSON(c, &input, true) { return }
	result, err := h.useCases.Login(c.Request.Context(), um.Login{Username: input.Username, Password: input.Password}, request.Metadata(c))
	if err != nil { response.Error(c, err); return }
	h.write(c, result)
}
func (h *Handler) Refresh(c *gin.Context) {
	if !request.NoBody(c) { return }
	raw, _ := c.Cookie("refresh_token")
	result, err := h.useCases.Refresh(c.Request.Context(), raw, request.Metadata(c))
	if err != nil {
		if errors.Is(err, fault.SessionExpired) { clearSession(c) }
		response.Error(c, err)
		return
	}
	h.write(c, result)
}
func (h *Handler) Logout(c *gin.Context) {
	if !request.NoBody(c) { return }
	raw, _ := c.Cookie("refresh_token")
	if err := h.useCases.Logout(c.Request.Context(), raw, request.Metadata(c)); err != nil { response.Error(c, err); return }
	clearSession(c)
	c.Status(http.StatusNoContent)
}
