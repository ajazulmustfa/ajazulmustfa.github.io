package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"portfolio/repository"
	"portfolio/services"
	"portfolio/utils"
)

func GetProfile(c *gin.Context) {
	c.JSON(http.StatusOK, repository.Profile())
}

func GetExperience(c *gin.Context) {
	c.JSON(http.StatusOK, repository.Experience())
}

func GetSkills(c *gin.Context) {
	c.JSON(http.StatusOK, repository.Skills())
}

func GetSocialLinks(c *gin.Context) {
	c.JSON(http.StatusOK, repository.SocialLinks())
}

func GetExpertise(c *gin.Context) {
	c.JSON(http.StatusOK, repository.Expertise())
}

func GetContactTypes(c *gin.Context) {
	c.JSON(http.StatusOK, repository.ContactTypes())
}

func GetProjects(c *gin.Context) {
	projects, err := services.GetProjects(c.Query("type"))
	if err != nil {
		utils.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, projects)
}

func GetProject(c *gin.Context) {
	project, found := services.GetProject(c.Param("id"))
	if !found {
		utils.Error(c, http.StatusNotFound, "Project not found")
		return
	}
	c.JSON(http.StatusOK, project)
}
