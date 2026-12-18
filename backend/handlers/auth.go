package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"portfolio/middleware"
	"portfolio/models"
	"portfolio/services"
	"portfolio/utils"
)

func Login(auth *services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")

		var request models.LoginRequest
		if err := utils.DecodeJSON(c, &request, 4096); err != nil {
			utils.Error(c, http.StatusBadRequest, "Invalid JSON request")
			return
		}

		response, err := auth.Login(request)
		switch {
		case errors.Is(err, services.ErrAuthUnavailable):
			utils.Error(c, http.StatusServiceUnavailable, "Admin login is not configured")
		case errors.Is(err, services.ErrInvalidCredentials):
			utils.Error(c, http.StatusUnauthorized, "Invalid email or password")
		case err != nil:
			utils.Error(c, http.StatusInternalServerError, "Unable to create access token")
		default:
			c.JSON(http.StatusOK, response)
		}
	}
}

func Me(c *gin.Context) {
	claims := middleware.Claims(c)
	if claims == nil {
		utils.Error(c, http.StatusUnauthorized, "Valid access token required")
		return
	}
	c.JSON(http.StatusOK, models.AuthUser{
		Email: claims.Subject,
		Role:  claims.Role,
	})
}

func Logout(auth *services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims := middleware.Claims(c)
		if claims == nil {
			utils.Error(c, http.StatusUnauthorized, "Valid access token required")
			return
		}
		auth.Logout(claims)
		c.Status(http.StatusNoContent)
	}
}
