package handlers

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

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
	if status, err := decodeContact(c, &request); err != nil {
		utils.Error(c, status, err.Error())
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

const maxContactMultipartBytes = services.MaxJDBytes + 32768

// Retain the original JSON contract for text-only inquiries.
func decodeContact(c *gin.Context, request *models.ContactRequest) (int, error) {
	mediaType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if mediaType != "multipart/form-data" {
		if err := utils.DecodeJSON(c, request, 32768); err != nil {
			return http.StatusBadRequest, errors.New("Invalid JSON request")
		}
		return 0, nil
	}

	if c.Request.ContentLength > maxContactMultipartBytes {
		return http.StatusRequestEntityTooLarge, errors.New("Choose a PDF up to 2 MB")
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxContactMultipartBytes)
	defer c.Request.Body.Close()
	if err := readContactMultipart(c.Request, request); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) || errors.Is(err, errJDTooLarge) {
			return http.StatusRequestEntityTooLarge, errors.New("Choose a PDF up to 2 MB")
		}
		if errors.Is(err, errInvalidJD) {
			return http.StatusBadRequest, err
		}
		return http.StatusBadRequest, errors.New("Invalid multipart inquiry")
	}
	return 0, nil
}

var (
	errJDTooLarge = errors.New("PDF too large")
	errInvalidJD  = errors.New("Job description must be a non-empty PDF")
)

// Read bounded parts into memory; never write uploads to the filesystem.
func readContactMultipart(r *http.Request, request *models.ContactRequest) error {
	reader, err := r.MultipartReader()
	if err != nil {
		return err
	}
	seen := make(map[string]bool, 5)
	fields := map[string]*string{
		"name": &request.Name, "email": &request.Email,
		"type": &request.Type, "message": &request.Message,
	}
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := part.FormName()
		if seen[name] {
			return errors.New("Duplicate multipart field")
		}
		seen[name] = true
		if name == "jd" {
			if !strings.HasSuffix(strings.ToLower(part.FileName()), ".pdf") {
				return errInvalidJD
			}
			data, err := io.ReadAll(io.LimitReader(part, services.MaxJDBytes+1))
			if err != nil {
				return err
			}
			if len(data) > services.MaxJDBytes {
				return errJDTooLarge
			}
			if err := services.ValidateJD(data); err != nil {
				return errInvalidJD
			}
			request.JD = data
			continue
		}
		target, ok := fields[name]
		if !ok || part.FileName() != "" {
			return errors.New("Unexpected multipart field")
		}
		value, err := io.ReadAll(io.LimitReader(part, 5001))
		if err != nil {
			return err
		}
		if len(value) > 5000 {
			return errors.New("Multipart field too long")
		}
		*target = string(value)
	}
}
