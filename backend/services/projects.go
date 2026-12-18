package services

import (
	"errors"
	"portfolio/models"
	"portfolio/repository"
	"strings"
)

func GetProjects(category string) (models.ProjectList, error) {
	category = strings.ToLower(strings.TrimSpace(category))
	if category == "" {
		category = "all"
	}

	categories := repository.ProjectCategories()
	valid := false
	for _, item := range categories {
		if item.ID == category || strings.EqualFold(item.Label, category) {
			category = item.ID
			valid = true
			break
		}
	}
	if !valid {
		return models.ProjectList{}, errors.New("Unknown project category")
	}

	projects := make([]models.Project, 0)
	for _, project := range repository.Projects() {
		if category == "all" || project.Category == category {
			projects = append(projects, project)
		}
	}
	return models.ProjectList{Categories: categories, Items: projects}, nil
}

func GetProject(id string) (models.Project, bool) {
	for _, project := range repository.Projects() {
		if project.ID == id {
			return project, true
		}
	}
	return models.Project{}, false
}
