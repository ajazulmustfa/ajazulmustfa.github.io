package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"portfolio/models"
	"portfolio/services"
	"portfolio/utils"
)

type SendContactFunc func(context.Context, models.ContactRequest) error

func Contact(send SendContactFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 32768)
		defer r.Body.Close()

		var request models.ContactRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
			utils.Error(w, http.StatusBadRequest, "Invalid JSON request")
			return
		}

		if err := services.ValidateContact(&request); err != nil {
			utils.Error(w, http.StatusBadRequest, err.Error())
			return
		}

		if err := send(r.Context(), request); err != nil {
			utils.Error(w, http.StatusServiceUnavailable, "Email service unavailable. Please use the email address shown.")
			return
		}
		utils.JSON(w, http.StatusOK, map[string]string{"status": "sent"})
	}
}
