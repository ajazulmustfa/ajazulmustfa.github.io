package services

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "net/http"
 "os"
 "time"
 "portfolio/models"
)

func SendContact(ctx context.Context, req models.ContactRequest) error {
 key,from,to:=os.Getenv("RESEND_API_KEY"),os.Getenv("CONTACT_FROM"),os.Getenv("CONTACT_TO")
 if key=="" || from=="" || to=="" {return errors.New("email configuration missing")}
 body,err:=json.Marshal(map[string]any{"from":from,"to":[]string{to},"reply_to":req.Email,"subject":"Portfolio inquiry: "+req.Type,"text":"Name: "+req.Name+"\nEmail: "+req.Email+"\n\n"+req.Message})
 if err!=nil{return err}
 r,err:=http.NewRequestWithContext(ctx,"POST","https://api.resend.com/emails",bytes.NewReader(body));if err!=nil{return err}
 r.Header.Set("Authorization","Bearer "+key);r.Header.Set("Content-Type","application/json")
 client:=http.Client{Timeout:10*time.Second};resp,err:=client.Do(r);if err!=nil{return err};defer resp.Body.Close()
 if resp.StatusCode<200 || resp.StatusCode>=300{return errors.New("email provider rejected request")};return nil
}
