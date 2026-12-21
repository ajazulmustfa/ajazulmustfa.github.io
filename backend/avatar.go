package main

import (
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "mime"
 "net/http"
 "net/url"
 "os"
 "strings"
 "time"
 "unicode/utf8"

 "github.com/gin-gonic/gin"
 "portfolio/middleware"
)

const avatarMaxVideo = 24 * 1024 * 1024

type avatarProxy struct {
 endpoint string
 secret string
 client *http.Client
}

type avatarRequest struct {
 Text string `json:"text"`
 Language string `json:"language"`
}

func newAvatarProxy(endpoint, secret string, client *http.Client) *avatarProxy {
 u, err := url.Parse(endpoint)
 if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "/render" || len(secret) < 32 {
  return &avatarProxy{}
 }
 return &avatarProxy{endpoint: endpoint, secret: secret, client: client}
}

func avatarClient() *http.Client {
 return &http.Client{Timeout: 165*time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {return errors.New("renderer redirects prohibited")}}
}

func registerAvatar(admin *gin.RouterGroup) {
 proxy := newAvatarProxy(os.Getenv("ID7M_AVATAR_RENDER_URL"), os.Getenv("ID7M_AVATAR_RENDER_SECRET"), avatarClient())
 admin.GET("/avatar/status", proxy.status)
 admin.POST("/avatar/render", middleware.RateLimit(2), proxy.render)
}

func (a *avatarProxy) status(c *gin.Context) {
 c.Header("Cache-Control","no-store")
 c.JSON(http.StatusOK,gin.H{"configured":a.endpoint!=""})
}

func (a *avatarProxy) render(c *gin.Context) {
 c.Header("Cache-Control","no-store")
 if a.endpoint=="" {
  c.JSON(http.StatusServiceUnavailable,gin.H{"error":"Avatar renderer not configured."});return
 }
 c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,12000)
 var body avatarRequest
 decoder:=json.NewDecoder(c.Request.Body);decoder.DisallowUnknownFields()
 if err:=decoder.Decode(&body);err!=nil {
  c.JSON(http.StatusBadRequest,gin.H{"error":"Invalid avatar request."});return
 }
 if err:=decoder.Decode(new(any));err!=io.EOF {
  c.JSON(http.StatusBadRequest,gin.H{"error":"Invalid avatar request."});return
 }
 body.Text=strings.TrimSpace(body.Text)
 if !utf8.ValidString(body.Text)||body.Text==""||utf8.RuneCountInString(body.Text)>1200||(body.Language!="hi-IN"&&body.Language!="en-IN") {
  c.JSON(http.StatusBadRequest,gin.H{"error":"Invalid text or language."});return
 }
 payload,_:=json.Marshal(body)
 req,err:=http.NewRequestWithContext(c.Request.Context(),http.MethodPost,a.endpoint,bytes.NewReader(payload))
 if err!=nil {c.Status(http.StatusServiceUnavailable);return}
 req.Header.Set("Content-Type","application/json")
 req.Header.Set("Authorization","Bearer "+a.secret)
 response,err:=a.client.Do(req)
 if err!=nil {c.JSON(http.StatusBadGateway,gin.H{"error":"Avatar renderer unavailable."});return}
 defer response.Body.Close()
 mediaType,_,_:=mime.ParseMediaType(response.Header.Get("Content-Type"))
 if response.StatusCode!=http.StatusOK||mediaType!="video/mp4"||response.ContentLength>avatarMaxVideo {
  c.JSON(http.StatusBadGateway,gin.H{"error":"Avatar renderer failed."});return
 }
 video,err:=io.ReadAll(io.LimitReader(response.Body,avatarMaxVideo+1))
 if err!=nil||len(video)<12||len(video)>avatarMaxVideo||string(video[4:8])!="ftyp" {
  c.JSON(http.StatusBadGateway,gin.H{"error":"Invalid avatar video."});return
 }
 c.Header("X-Content-Type-Options","nosniff")
 c.Data(http.StatusOK,"video/mp4",video)
}
