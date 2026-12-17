package handlers
import ("net/http"; "portfolio/models"; "portfolio/utils")
func GetProfile(w http.ResponseWriter, r *http.Request) { utils.JSON(w, models.Profile{Name:"Ajazul Mustfa", Role:"Golang Backend Developer"}) }
