package handlers

import (
 "encoding/json"
 "io"
 "net/http"
 "net/mail"
 "os"
 "strings"
 "sync"
 "time"
 "portfolio/models"
 "portfolio/services"
)

var contactLimit struct { sync.Mutex; start time.Time; count int }

func Contact(w http.ResponseWriter,r *http.Request) {
 origin:=r.Header.Get("Origin")
 allowed:=os.Getenv("CONTACT_ALLOWED_ORIGIN")
 w.Header().Set("Vary","Origin")
 if origin!="" && (allowed=="" || origin!=allowed) { http.Error(w,"Origin not allowed",403);return }
 if origin!="" { w.Header().Set("Access-Control-Allow-Origin",origin) }
 w.Header().Set("Access-Control-Allow-Methods","POST, OPTIONS")
 w.Header().Set("Access-Control-Allow-Headers","Content-Type")
 if r.Method=="OPTIONS" { w.WriteHeader(204);return }
 r.Body=http.MaxBytesReader(w,r.Body,16384)
 var req models.ContactRequest
 d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
 if d.Decode(&req)!=nil || d.Decode(new(any))!=io.EOF {http.Error(w,"Invalid request",400);return}
 req.Name=strings.TrimSpace(req.Name);req.Email=strings.TrimSpace(req.Email);req.Type=strings.TrimSpace(req.Type);req.Message=strings.TrimSpace(req.Message)
 addr,err:=mail.ParseAddress(req.Email)
 if err!=nil || addr.Address!=req.Email || len(req.Email)>254 || len(req.Name)==0 || len(req.Name)>120 || len(req.Type)==0 || len(req.Type)>120 || len(req.Message)==0 || len(req.Message)>5000 || strings.ContainsAny(req.Name+req.Type,"\r\n") {http.Error(w,"Invalid fields",400);return}
 contactLimit.Lock()
 if time.Since(contactLimit.start)>=time.Minute {contactLimit.start=time.Now();contactLimit.count=0}
 if contactLimit.count>=5 {contactLimit.Unlock();w.Header().Set("Retry-After","60");http.Error(w,"Try later",429);return}
 contactLimit.count++;contactLimit.Unlock()
 if services.SendContact(r.Context(),req)!=nil {http.Error(w,"Email service unavailable",503);return}
 w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(map[string]string{"status":"sent"})
}
