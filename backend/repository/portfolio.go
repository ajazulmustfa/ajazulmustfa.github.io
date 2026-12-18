package repository

import "portfolio/models"

// Portfolio content is kept here until a database is actually needed.
func Profile() models.Profile {
	return models.Profile{
		Name: "Ajazul Mustfa",
		FirstName: "Ajazul",
		LastName: "Mustfa",
		Role: "Golang Backend Developer",
		Roles: []string{"Backend Engineer", "Golang Developer", "REST API Developer"},
		Description: "Backend software engineer with 2+ years of experience building scalable REST APIs in Go, optimizing databases and supporting high-traffic production systems.",
		Availability: "Open to full-time backend opportunities",
		Location: "Based in India",
		Email: "ajazulmustfa@gmail.com",
		Resume: "Ajazul.pdf",
		Highlights: []models.Metric{
			{Value: "2024", Label: "Started at Evozone"},
			{Value: "50+", Label: "APIs developed"},
			{Value: "~30%", Label: "Lower API response latency"},
			{Value: "600+", Label: "APIs across the platform"},
		},
	}
}

func SocialLinks() []models.SocialLink {
	return []models.SocialLink{
		{Name: "GitHub", URL: "https://github.com/ajazulmustfa"},
		{Name: "LinkedIn", URL: "https://www.linkedin.com/in/ajazul-mustfa-865b07218/"},
		{Name: "CodeChef", URL: "https://www.codechef.com/users/ajazul_0704"},
	}
}

func Skills() []models.Skill {
	return []models.Skill{
		{Name: "Go", Category: "Backend", Symbol: "Go"},
		{Name: "MySQL", Category: "Database", Symbol: "SQL"},
		{Name: "Redis", Category: "Caching", Symbol: "R"},
		{Name: "Docker", Category: "Containers", Symbol: "D"},
		{Name: "Kubernetes", Category: "Orchestration", Symbol: "K"},
		{Name: "AWS EC2", Category: "Cloud", Symbol: "AWS"},
		{Name: "Git", Category: "Version control", Symbol: "Git"},
		{Name: "Postman", Category: "API testing", Symbol: "API"},
		{Name: "Linux", Category: "Operating systems", Symbol: "L"},
	}
}

func Experience() models.Experience {
	return models.Experience{
		Company: "Evozone Technolab Pvt Ltd",
		Role: "Software Developer · API Team",
		Start: "June 2024",
		Period: "June 2024 – Present",
		About: []string{
			"I work as a Backend Developer at Evozone Technolab, specializing in Golang-based REST API development, database optimization, and backend performance improvements. My responsibilities include designing, developing, testing, and maintaining scalable and reliable backend services.",
			"I have optimized API performance through SQL query refactoring, database indexing, and caching strategies, achieving approximately 30% reduction in response latency. My work focuses on improving system performance, scalability, code quality, and application reliability.",
		},
		Responsibilities: []string{
			"Developed 50+ APIs within a large sports gaming platform ecosystem.",
			"Reduced API response latency by approximately 30%.",
			"Worked on SQL optimization, secure parameterized queries and API testing.",
			"Used Go, MySQL, Redis, Docker and Kubernetes in backend engineering work.",
		},
	}
}

func Expertise() []models.Expertise {
	return []models.Expertise{
		{Icon: "code", Title: "Backend development", Description: "Maintainable Go services, business logic and modular application architecture."},
		{Icon: "api", Title: "REST API development", Description: "Well-structured endpoints, validation, integration and automated tests."},
		{Icon: "db", Title: "Database optimization", Description: "Query analysis, SQL indexing, caching and performance troubleshooting."},
		{Icon: "cloud", Title: "Cloud & deployment", Description: "Containerized applications, Linux setup and deployment support."},
		{Icon: "shield", Title: "API quality & security", Description: "Input validation, parameterized queries, testing and bug fixes."},
		{Icon: "git", Title: "Maintenance & improvements", Description: "Improve existing Go codebases with practical refactoring and debugging."},
	}
}

func ContactTypes() []string {
	types := []string{"Full-time opportunity", "Recruiter introduction", "Technical discussion", "Other"}
	for _, expertise := range Expertise() {
		types = append(types, expertise.Title)
	}
	return types
}
