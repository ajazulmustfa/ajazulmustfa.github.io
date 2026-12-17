package handlers
import ("net/http"; "portfolio/utils")
func GetExperience(w http.ResponseWriter, r *http.Request) { utils.JSON(w, map[string]string{"company":"Evozone Technolab Pvt Ltd","role":"Software Developer","start":"June 2024"}) }
