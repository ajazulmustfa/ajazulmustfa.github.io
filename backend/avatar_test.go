package main

import (
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "github.com/gin-gonic/gin"
)

func TestAvatarProxy(t *testing.T){
 gin.SetMode(gin.TestMode)
 secret:=strings.Repeat("x",32)
 worker:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Header.Get("Authorization")!="Bearer "+secret{t.Error("missing worker secret")}
  if r.URL.Path!="/render"{t.Error("invalid path")}
  w.Header().Set("Content-Type","video/mp4")
  w.Write([]byte("\x00\x00\x00\x18ftypisom"))
 }))
 defer worker.Close()
 good:=newAvatarProxy(worker.URL+"/render",secret,worker.Client())
 disabled:=newAvatarProxy("http://example.com/render",secret,worker.Client())
 router:=gin.New();router.POST("/enabled",good.render);router.POST("/disabled",disabled.render)
 router.GET("/status",disabled.status)
 for _,tc:=range []struct{path,body string;code int}{
  {"/disabled",`{"text":"hello","language":"en-IN"}`,503},
  {"/enabled",`{"text":"hello","language":"en-IN"}`,200},
  {"/enabled",`{"text":"hello","language":"xx"}`,400},
  {"/enabled",`{"text":"hello","language":"en-IN","url":"https://bad.test"}`,400},
  {"/enabled",`{"text":"hello","language":"en-IN"}{}`,400},
 }{
  rec:=httptest.NewRecorder()
  router.ServeHTTP(rec,httptest.NewRequest("POST",tc.path,strings.NewReader(tc.body)))
  if rec.Code!=tc.code{t.Errorf("%s: got %d, want %d",tc.body,rec.Code,tc.code)}
 }
 rec:=httptest.NewRecorder();router.ServeHTTP(rec,httptest.NewRequest("GET","/status",nil))
 if rec.Body.String()!=`{"configured":false}`{t.Error(rec.Body.String())}
}
