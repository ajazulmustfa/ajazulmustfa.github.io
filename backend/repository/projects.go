package repository

import "portfolio/models"

func ProjectCategories() []models.Category {
	return []models.Category{
		{ID: "all", Label: "All"},
		{ID: "backend", Label: "Backend"},
		{ID: "developer-tools", Label: "Developer Tools"},
		{ID: "cloud", Label: "Cloud"},
	}
}

func Projects() []models.Project {
	return []models.Project{
		{
			ID: "stats",
			Title: "High-Performance REST API Optimization",
			Category: "backend",
			Type: "Backend",
			Tags: []string{"Golang", "MySQL", "Redis", "REST APIs"},
			Description: "Optimized backend services through SQL query refactoring, database indexing, and caching strategies. Reduced API response latency by approximately 30%, improving system efficiency and responsiveness.",
			Image: "images/stats.webp",
			Details: []string{
				"Analyzed query plans using EXPLAIN and tuned database indexes.",
				"Refactored queries and reduced redundant application loops.",
				"Used caching to reduce repeated work and improve API response times.",
			},
			Metric: "~30%",
			MetricLabel: "latency reduction",
			Note: "Professional work at Evozone Technolab. The visual illustrates the change.",
		},
		{
			ID: "validator",
			Title: "Schema Validator",
			Category: "developer-tools",
			Type: "Developer Tools",
			Tags: []string{"JavaScript", "Validation", "API"},
			Description: "I built a JavaScript tool to flag mismatches in API schemas during development.",
			Image: "images/validator.webp",
			Details: []string{
				"Created a JavaScript tool to validate schema structure.",
				"Helped streamline checks for API developers.",
				"Focused on catching structural issues earlier in the development workflow.",
			},
			Metric: "Schema",
			MetricLabel: "validation utility",
			Note: "Professional work at Evozone Technolab. The visual illustrates the change.",
		},
		{
			ID: "cloud",
			Title: "Go API on AWS EC2",
			Category: "cloud",
			Type: "Cloud",
			Tags: []string{"Go", "AWS EC2", "Linux"},
			Description: "I deployed a Go service on Amazon Linux, then checked its health endpoint locally and through Postman.",
			Image: "images/cloud.webp",
			Details: []string{
				"Provisioned an EC2 instance and set up SSH access.",
				"Ran the Go service on Linux and verified its local health endpoint.",
				"Tested API responses using Postman.",
			},
			Metric: "200 OK",
			MetricLabel: "health endpoint test",
			Note: "Personal deployment exercise on Amazon EC2.",
		},
	}
}
