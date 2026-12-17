package main
import ("net/http/httptest"; "testing")
func TestRoutes(t *testing.T) { app := NewApplication(); for _, path := range []string{"health","profile","social-links","skills","projects","experience"} { w := httptest.NewRecorder(); app.Router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/"+path,nil)); if w.Code != 200 { t.Errorf("%s: %d",path,w.Code) } } }
