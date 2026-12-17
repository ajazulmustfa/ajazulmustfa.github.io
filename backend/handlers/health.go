package handlers
import ("net/http"; "portfolio/utils")
func Health(w http.ResponseWriter, r *http.Request) { utils.JSON(w, map[string]string{"status":"success"}) }
