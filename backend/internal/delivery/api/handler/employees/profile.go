package employees

import (
	"net/http"

	"TMC_MVP/internal/delivery/api/response"

	"github.com/gin-gonic/gin"
)

func (h *Handler) GetSelf(c *gin.Context) {
	result, err := h.useCases.GetSelf(c.Request.Context(), c.GetString("account_id"))
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("ETag", response.ETag(result.Version))
	c.JSON(http.StatusOK, employeeDTO(result))
}
