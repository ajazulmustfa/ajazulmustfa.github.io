package handlers
import ("net/http"; "portfolio/utils")
func GetProjects(w http.ResponseWriter, r *http.Request) { utils.JSON(w, []string{"Player Stats API","Schema Validator","Go API on AWS EC2"}) }
