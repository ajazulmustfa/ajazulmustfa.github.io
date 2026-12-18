package handlers

import (
	"net/http"
	"portfolio/repository"
	"portfolio/services"
	"portfolio/utils"
)

func GetProfile(w http.ResponseWriter, r *http.Request) {
	utils.JSON(w, http.StatusOK, repository.Profile())
}

func GetExperience(w http.ResponseWriter, r *http.Request) {
	utils.JSON(w, http.StatusOK, repository.Experience())
}

func GetSkills(w http.ResponseWriter, r *http.Request) {
	utils.JSON(w, http.StatusOK, repository.Skills())
}

func GetSocialLinks(w http.ResponseWriter, r *http.Request) {
	utils.JSON(w, http.StatusOK, repository.SocialLinks())
}

func GetExpertise(w http.ResponseWriter, r *http.Request) {
	utils.JSON(w, http.StatusOK, repository.Expertise())
}

func GetContactTypes(w http.ResponseWriter, r *http.Request) {
	utils.JSON(w, http.StatusOK, repository.ContactTypes())
}

func GetProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := services.GetProjects(r.URL.Query().Get("type"))
	if err != nil {
		utils.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	utils.JSON(w, http.StatusOK, projects)
}

func GetProject(w http.ResponseWriter, r *http.Request) {
	project, found := services.GetProject(r.PathValue("id"))
	if !found {
		utils.Error(w, http.StatusNotFound, "Project not found")
		return
	}
	utils.JSON(w, http.StatusOK, project)
}
