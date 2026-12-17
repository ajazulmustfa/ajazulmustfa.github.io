package models

import "net/http"

type Application struct { Port string; Router *http.ServeMux }
type Profile struct { Name string `json:"name"`; Role string `json:"role"` }
type SocialLink struct { Name string `json:"name"`; URL string `json:"url"` }
