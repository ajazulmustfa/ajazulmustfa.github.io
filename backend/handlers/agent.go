package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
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
