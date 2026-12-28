package handlers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"portfolio/career"
	"portfolio/middleware"
	"portfolio/utils"
)

type CareerHandler struct{ service *career.Service }

func RegisterCareer(admin *gin.RouterGroup, service *career.Service) {
	h := &CareerHandler{service: service}
	routes := admin.Group("/career", h.requireDatabase)
	routes.GET("/state", h.State)
	routes.POST("/sources", middleware.RateLimit(12), h.AddSource)
	routes.POST("/sources/remove", h.RemoveSource)
	routes.POST("/discovery", middleware.RateLimit(6), h.Discover)
	routes.POST("/settings", h.Settings)
	routes.POST("/preparation", middleware.RateLimit(6), h.PreparationSettings)
	routes.POST("/tracking", h.requireOwnerIntegrations, middleware.RateLimit(6), h.TrackingSettings)
	routes.POST("/tracking/clear", h.requireOwnerIntegrations, middleware.RateLimit(4), h.ClearTracking)
	routes.POST("/portal-apply", h.requireOwnerIntegrations, middleware.RateLimit(6), h.PortalApplySettings)
	routes.POST("/email-apply", h.requireOwnerIntegrations, middleware.RateLimit(6), h.EmailApplySettings)
	routes.POST("/email-apply/resume", h.requireOwnerIntegrations, middleware.RateLimit(4), h.EmailResume)
	routes.POST("/email-apply/resume/delete", h.requireOwnerIntegrations, middleware.RateLimit(4), h.DeleteEmailResume)
	routes.GET("/resume", h.Resume)
	routes.POST("/resume", h.SaveResume)
	routes.POST("/resume/pdf", middleware.RateLimit(5), h.PDF)
	routes.GET("/messages", h.Messages)
	routes.POST("/messages", middleware.RateLimit(6), h.Chat)
	routes.POST("/messages/clear", h.ClearMessages)
	routes.POST("/applications", h.QueueApplication)
	routes.POST("/applications/prepare", middleware.RateLimit(6), h.PrepareApplication)
	routes.GET("/profile", h.ApplicantProfile)
	routes.POST("/profile", middleware.RateLimit(12), h.SaveApplicantProfile)
	routes.GET("/applications/:id/draft", h.ApplicationDraft)
	routes.POST("/applications/:id/draft", middleware.RateLimit(12), h.SaveApplicationDraft)
	routes.POST("/applications/update", h.UpdateApplication)
}

func (h *CareerHandler) requireOwnerIntegrations(c *gin.Context) {
	if !h.service.OwnerIntegrations() {
		utils.Error(c, http.StatusForbidden, "Owner-only integration")
		return
	}
	c.Next()
}

func (h *CareerHandler) requireDatabase(c *gin.Context) {
	if !h.service.Available() {
		utils.Error(c, http.StatusServiceUnavailable, "Career database is not configured")
		return
	}
	c.Next()
}

func careerContext(c *gin.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(c.Request.Context(), 8*time.Second)
}

func careerResponse(c *gin.Context, value any, err error) {
	switch {
	case err == nil:
		c.JSON(http.StatusOK, value)
	case errors.Is(err, career.ErrInvalid):
		utils.Error(c, http.StatusBadRequest, "Invalid request or unsupported file")
	case errors.Is(err, career.ErrConflict):
		utils.Error(c, http.StatusConflict, "Operation already active, duplicated or limit reached")
	case errors.Is(err, career.ErrUnavailable):
		utils.Error(c, http.StatusServiceUnavailable, "Feature is not configured")
	case errors.Is(err, career.ErrSource):
		utils.Error(c, http.StatusBadRequest, "Board unavailable or no sources configured")
	case errors.Is(err, career.ErrProviderAuth):
		utils.Error(c, http.StatusBadGateway, "AI provider rejected credentials; check server key and permissions")
	case errors.Is(err, career.ErrProviderQuota):
		utils.Error(c, http.StatusTooManyRequests, "AI provider rate limit or quota reached; retry later or review your free quota")
	case errors.Is(err, career.ErrProviderRequest):
		utils.Error(c, http.StatusBadGateway, "AI provider rejected model or tool request; check model compatibility")
	case errors.Is(err, career.ErrProvider):
		utils.Error(c, http.StatusBadGateway, "AI provider unavailable; check configuration or quota")
	default:
		utils.Error(c, http.StatusInternalServerError, "Career request failed")
	}
}
func done(c *gin.Context, err error) { careerResponse(c, gin.H{"status": "success"}, err) }
func decodeCareer(c *gin.Context, value any, limit int64) bool {
	if err := utils.DecodeJSON(c, value, limit); err != nil {
		careerResponse(c, nil, career.ErrInvalid)
		return false
	}
	return true
}

func (h *CareerHandler) State(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx, cancel := careerContext(c)
	defer cancel()
	sources, err := h.service.Sources(ctx)
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	runs, err := h.service.Runs(ctx)
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	jobs, err := h.service.Jobs(ctx)
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	settings, err := h.service.Settings(ctx)
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	apps, err := h.service.Applications(ctx)
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	preparation, err := h.service.PreparationStatus(ctx)
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	emailApply, err := h.service.EmailApplyStatus(ctx)
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	// Descriptions are only retrieved in the AI's bounded read-only tool, not each poll.
	for i := range jobs {
		jobs[i].Description = ""
	}
	for i := range apps {
		apps[i].Job.Description = ""
	}
	portalApply, err := h.service.PortalApplyStatus(ctx)
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	tracking, err := h.service.TrackingStatus(ctx)
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	reports, err := h.service.DailyReports(ctx, time.Now())
	if err != nil {
		careerResponse(c, nil, err)
		return
	}
	careerResponse(c, gin.H{"sources": sources, "runs": runs, "jobs": jobs, "settings": settings, "applications": apps, "preparation": preparation, "emailApply": emailApply, "portalApply": portalApply, "tracking": tracking, "dailyReports": reports, "aiAvailable": h.service.AIAvailable(), "aiStatus": h.service.AIStatus(), "pdfAvailable": h.service.PDFAvailable(), "workerEnabled": h.service.WorkerEnabled(), "chatDiscoveryAvailable": h.service.WorkerEnabled() && h.service.AIAvailable()}, nil)
}
func (h *CareerHandler) AddSource(c *gin.Context) {
	var input struct {
		Company   string `json:"company"`
		Provider  string `json:"provider"`
		Slug      string `json:"slug"`
		Confirmed bool   `json:"confirmed"`
	}
	if !decodeCareer(c, &input, 2048) {
		return
	}
	if !input.Confirmed {
		careerResponse(c, nil, career.ErrInvalid)
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.AddSource(ctx, career.Source{Company: input.Company, Provider: input.Provider, Slug: input.Slug}))
}
func (h *CareerHandler) RemoveSource(c *gin.Context) {
	var input struct {
		ID int64 `json:"id"`
	}
	if !decodeCareer(c, &input, 1024) {
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.RemoveSource(ctx, input.ID))
}
func (h *CareerHandler) Discover(c *gin.Context) {
	var f career.Filters
	if !decodeCareer(c, &f, 2048) {
		return
	}
	if !h.service.WorkerEnabled() {
		careerResponse(c, nil, career.ErrUnavailable)
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.Queue(ctx, f))
}
func (h *CareerHandler) Settings(c *gin.Context) {
	var v career.Settings
	if !decodeCareer(c, &v, 2048) {
		return
	}
	if v.Enabled && !h.service.WorkerEnabled() {
		careerResponse(c, nil, career.ErrUnavailable)
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.SaveSettings(ctx, v))
}
func (h *CareerHandler) Resume(c *gin.Context) {
	ctx, cancel := careerContext(c)
	defer cancel()
	value, err := h.service.Resume(ctx)
	careerResponse(c, gin.H{"content": value}, err)
}
func (h *CareerHandler) SaveResume(c *gin.Context) {
	var input struct {
		Content string `json:"content"`
	}
	if !decodeCareer(c, &input, 65536) {
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.SaveResume(ctx, input.Content))
}
func (h *CareerHandler) PDF(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, career.MaxPDFBytes)
	defer c.Request.Body.Close()
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		careerResponse(c, nil, career.ErrInvalid)
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	value, err := career.ParsePDF(ctx, raw)
	// Return extracted text for review; uploading doesn't overwrite a stored resume.
	careerResponse(c, gin.H{"content": value}, err)
}
func (h *CareerHandler) Messages(c *gin.Context) {
	ctx, cancel := careerContext(c)
	defer cancel()
	value, err := h.service.Messages(ctx)
	careerResponse(c, value, err)
}
func (h *CareerHandler) Chat(c *gin.Context) {
	var input struct {
		Message       string          `json:"message"`
		ResumeConsent bool            `json:"resumeConsent"`
		Discovery     *career.Filters `json:"discovery,omitempty"`
	}
	if !decodeCareer(c, &input, 8192) {
		return
	}
	value, err := h.service.ChatWithDiscovery(c.Request.Context(), input.Message, input.ResumeConsent, input.Discovery)
	careerResponse(c, value, err)
}
func (h *CareerHandler) ClearMessages(c *gin.Context) {
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.ClearMessages(ctx))
}
func (h *CareerHandler) QueueApplication(c *gin.Context) {
	var input struct {
		ID int64 `json:"id"`
	}
	if !decodeCareer(c, &input, 1024) {
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.QueueApplication(ctx, input.ID))
}
func (h *CareerHandler) PrepareApplication(c *gin.Context) {
	var input struct {
		ID            int64 `json:"id"`
		ResumeConsent bool  `json:"resumeConsent"`
	}
	if !decodeCareer(c, &input, 1024) {
		return
	}
	value, err := h.service.PrepareApplication(c.Request.Context(), input.ID, input.ResumeConsent)
	careerResponse(c, gin.H{"draft": value}, err)
}
func (h *CareerHandler) UpdateApplication(c *gin.Context) {
	var input struct {
		ID                 int64  `json:"id"`
		Status             string `json:"status"`
		Notes              string `json:"notes"`
		ConfirmedSubmitted bool   `json:"confirmedSubmitted"`
	}
	if !decodeCareer(c, &input, 8192) {
		return
	}
	if input.Status == "applied" && !input.ConfirmedSubmitted {
		careerResponse(c, nil, career.ErrInvalid)
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.UpdateApplication(ctx, input.ID, input.Status, input.Notes))
}

func (h *CareerHandler) ApplicantProfile(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx, cancel := careerContext(c)
	defer cancel()
	value, err := h.service.ApplicantProfile(ctx)
	careerResponse(c, value, err)
}

func (h *CareerHandler) SaveApplicantProfile(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var input career.ProfileRecord
	if !decodeCareer(c, &input, 8192) {
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	value, err := h.service.SaveApplicantProfile(ctx, input)
	careerResponse(c, value, err)
}

func (h *CareerHandler) ApplicationDraft(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		careerResponse(c, nil, career.ErrInvalid)
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	value, err := h.service.ApplicationDraft(ctx, id)
	careerResponse(c, value, err)
}

func (h *CareerHandler) SaveApplicationDraft(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		careerResponse(c, nil, career.ErrInvalid)
		return
	}
	var input career.DraftRecord
	if !decodeCareer(c, &input, 262144) {
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	value, err := h.service.SaveApplicationDraft(ctx, id, input)
	careerResponse(c, value, err)
}

func (h *CareerHandler) PreparationSettings(c *gin.Context) {
	var input career.PreparationSettings
	if !decodeCareer(c, &input, 2048) {
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.SavePreparationSettings(ctx, input))
}

func (h *CareerHandler) TrackingSettings(c *gin.Context) {
	var input career.TrackingSettings
	if !decodeCareer(c, &input, 1024) {
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.SaveTrackingSettings(ctx, input))
}

func (h *CareerHandler) ClearTracking(c *gin.Context) {
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.ClearTracking(ctx))
}

func (h *CareerHandler) PortalApplySettings(c *gin.Context) {
	var input career.PortalApplySettings
	if !decodeCareer(c, &input, 8000) {
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.SavePortalApplySettings(ctx, input))
}

func (h *CareerHandler) EmailApplySettings(c *gin.Context) {
	var input career.EmailApplySettings
	if !decodeCareer(c, &input, 16000) {
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.SaveEmailApplySettings(ctx, input))
}

func (h *CareerHandler) EmailResume(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, career.MaxPDFBytes)
	defer c.Request.Body.Close()
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil || len(raw) == 0 {
		careerResponse(c, nil, career.ErrInvalid)
		return
	}
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.SaveEmailResume(ctx, raw))
}

func (h *CareerHandler) DeleteEmailResume(c *gin.Context) {
	ctx, cancel := careerContext(c)
	defer cancel()
	done(c, h.service.SaveEmailResume(ctx, nil))
}
