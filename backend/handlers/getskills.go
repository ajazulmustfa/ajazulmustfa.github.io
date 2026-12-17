package handlers
import ("net/http"; "portfolio/utils")
func GetSkills(w http.ResponseWriter, r *http.Request) { utils.JSON(w, []string{"Go","MySQL","Redis","Docker","Kubernetes","AWS EC2","Git","Postman","Linux"}) }
