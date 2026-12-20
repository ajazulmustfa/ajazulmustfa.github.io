package handlers

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"portfolio/models"
	"portfolio/services"
	"portfolio/utils"
)

type JobHandler struct {
	boards      []services.JobBoard
	saved       *services.SavedJobs
	configError error
}

func NewJobHandler() *JobHandler {
	boards, err := services.ParseJobBoards(os.Getenv("JOB_BOARDS"))
	path := privateSavedPath(os.Getenv("JOB_SAVED_FILE"))

	return &JobHandler{boards: boards, saved: services.NewSavedJobs(path), configError: err}
}

// Require an absolute path outside the static frontend root.
func privateSavedPath(path string) string {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) {
		return ""
	}
	frontend := os.Getenv("FRONTEND_DIR")
	if frontend == "" {
		frontend = "../frontend"
	}
	root, err := filepath.Abs(frontend)
	if err != nil {
		return ""
	}
	relative, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
		return ""
	}
	return filepath.Clean(path)
}

func (h *JobHandler) Search(c *gin.Context) {
	location := strings.TrimSpace(c.Query("location"))
	workplace := c.Query("workplace")
	if len(location) > 100 || (workplace != "" && workplace != "Remote" && workplace != "Hybrid" && workplace != "OnSite") {
		utils.Error(c, http.StatusBadRequest, "Invalid job filters")
		return
	}
	if h.configError != nil || len(h.boards) == 0 {
		utils.Error(c, http.StatusServiceUnavailable, "Job boards are not configured")
		return
	}
	result := services.SearchJobs(c.Request.Context(), h.boards, models.JobFilters{
		Location: location, Workplace: workplace,
	}, time.Now())
	c.JSON(http.StatusOK, result)
}

func (h *JobHandler) ListSaved(c *gin.Context) {
	jobs, err := h.saved.List()
	writeSavedResponse(c, jobs, err)
}

func (h *JobHandler) Save(c *gin.Context) {
	var job models.Job
	if err := utils.DecodeJSON(c, &job, 8192); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid job")
		return
	}
	jobs, err := h.saved.Save(job)
	writeSavedResponse(c, jobs, err)
}

func (h *JobHandler) Remove(c *gin.Context) {
	var request struct {
		ApplyURL string `json:"applyUrl"`
	}
	if err := utils.DecodeJSON(c, &request, 2048); err != nil || request.ApplyURL == "" {
		utils.Error(c, http.StatusBadRequest, "Invalid job")
		return
	}
	jobs, err := h.saved.Remove(request.ApplyURL)
	writeSavedResponse(c, jobs, err)
}

func writeSavedResponse(c *gin.Context, jobs []models.Job, err error) {
	switch {
	case errors.Is(err, services.ErrSavedDisabled):
		utils.Error(c, http.StatusServiceUnavailable, "Saved jobs are not configured")
	case errors.Is(err, services.ErrInvalidJob):
		utils.Error(c, http.StatusBadRequest, "Invalid job")
	case errors.Is(err, services.ErrSavedLimit):
		utils.Error(c, http.StatusConflict, "Saved jobs limit reached")
	case err != nil:
		utils.Error(c, http.StatusInternalServerError, "Unable to access saved jobs")
	default:
		c.JSON(http.StatusOK, jobs)
	}
}
