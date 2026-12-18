package handlers

import (
	"net/http"
	"portfolio/utils"
)

func Health(w http.ResponseWriter, r *http.Request) {
	utils.JSON(w, http.StatusOK, map[string]string{"status": "success"})
}
