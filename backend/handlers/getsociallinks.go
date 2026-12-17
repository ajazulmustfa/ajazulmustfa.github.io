package handlers
import ("net/http"; "portfolio/models"; "portfolio/utils")
func GetSocialLinks(w http.ResponseWriter, r *http.Request) { utils.JSON(w, []models.SocialLink{{Name:"GitHub",URL:"https://github.com/ajazulmustfa"},{Name:"LinkedIn",URL:"https://www.linkedin.com/in/ajazul-mustfa-865b07218/"},{Name:"CodeChef",URL:"https://www.codechef.com/users/ajazul_0704"}}) }
