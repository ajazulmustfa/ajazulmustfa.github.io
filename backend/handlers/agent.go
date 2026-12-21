package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"portfolio/career"
)

type agentModule struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

func AgentDashboard(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"phase":      2,
		"automation": "disabled",
		"modules": []agentModule{
			{Name: "Job finder", Status: "available"},
			{Name: "Resume matching", Status: "planned"},
			{Name: "Applications", Status: "planned"},
			{Name: "Application tracker", Status: "planned"},
		},
	})
}

func CareerDashboard(service *career.Service) gin.HandlerFunc {
	handler := &CareerHandler{service: service}
	return handler.Dashboard
}

func (h *CareerHandler) Dashboard(c *gin.Context) {
	if !h.service.Available() {
		AgentDashboard(c)
		return
	}
	aiStatus := "not configured"
	if h.service.AIAvailable() {
		aiStatus = "configured"
	}
	c.JSON(http.StatusOK, gin.H{
		"phase": 3, "automation": "manual approval only",
		"modules": []agentModule{
			{Name: "Job discovery", Status: "available"},
			{Name: "AI chat and resume matching", Status: aiStatus},
			{Name: "Resume storage", Status: "available"},
			{Name: "Application tracker", Status: "available"},
		},
	})
}
