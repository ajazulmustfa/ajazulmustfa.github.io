package models

import "net/http"

type Application struct { Port string; Router *http.ServeMux }
type Profile struct { Name string `json:"name"`; Role string `json:"role"` }
type SocialLink struct { Name string `json:"name"`; URL string `json:"url"` }

type ContactRequest struct { Name string `json:"name"`; Email string `json:"email"`; Type string `json:"type"`; Message string `json:"message"` }
