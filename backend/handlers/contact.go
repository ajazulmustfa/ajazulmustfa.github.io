package handlers

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"portfolio/models"
	"portfolio/services"
	"portfolio/utils"
)

type SendContactFunc func(context.Context, models.ContactRequest) error

type contactHandler struct {
	send SendContactFunc
}

func Contact(send SendContactFunc) gin.HandlerFunc {
	h := &contactHandler{send: send}
	return h.handle
}

func (h *contactHandler) handle(c *gin.Context) {
	var request models.ContactRequest
	if err := utils.DecodeJSON(c, &request, 32768); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid JSON request")
		return
	}
	if err := services.ValidateContact(&request); err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.send(c.Request.Context(), request); err != nil {
		utils.Error(c, http.StatusServiceUnavailable, "Email service unavailable. Please use the email address shown.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "sent"})
}
