package models

type Profile struct {
	Name         string   `json:"name"`
	FirstName    string   `json:"firstName"`
	LastName     string   `json:"lastName"`
	Role         string   `json:"role"`
	Roles        []string `json:"roles"`
	Description  string   `json:"description"`
	Availability string   `json:"availability"`
	Location     string   `json:"location"`
	Email        string   `json:"email"`
	Resume       string   `json:"resume"`
	Highlights   []Metric `json:"highlights"`
}

type Metric struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type SocialLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type Skill struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Symbol   string `json:"symbol"`
}

type Experience struct {
	Company        string   `json:"company"`
	Role           string   `json:"role"`
	Start          string   `json:"start"`
	Period         string   `json:"period"`
	About          []string `json:"about"`
	Responsibilities []string `json:"responsibilities"`
}

type Category struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Project struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Category    string   `json:"category"`
	Type        string   `json:"type"`
	Tags        []string `json:"tags"`
	Description string   `json:"description"`
	Image       string   `json:"image"`
	Details     []string `json:"details"`
	Metric      string   `json:"metric"`
	MetricLabel string   `json:"metricLabel"`
	Note        string   `json:"note"`
}

type ProjectList struct {
	Categories []Category `json:"categories"`
	Items      []Project  `json:"items"`
}

type Expertise struct {
	Icon        string `json:"icon"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type ContactRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Type    string `json:"type"`
	Message string `json:"message"`
	JD      []byte `json:"-"`
}
