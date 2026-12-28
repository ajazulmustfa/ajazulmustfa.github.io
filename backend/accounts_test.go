package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"portfolio/career"
	"portfolio/database"
	"portfolio/models"
)

type accountTestMessage struct {
	to, subject, body string
}

type accountTestMailbox struct {
	queue chan accountTestMessage
}

func (m *accountTestMailbox) send(_ context.Context, to, subject, body string) error {
	m.queue <- accountTestMessage{to, subject, body}
	return nil
}

func (m *accountTestMailbox) next(t *testing.T, to, subject string) accountTestMessage {
	t.Helper()
	select {
	case msg := <-m.queue:
		if msg.to != to || !strings.Contains(msg.subject, subject) {
			t.Fatalf("unexpected account email recipient or subject: %s", msg.subject)
		}
		return msg
	case <-time.After(10*time.Second):
		t.Fatal("expected account mail not received")
		return accountTestMessage{}
	}
}

func TestAccountTokenAndPasswordValidation(t *testing.T) {
	token, digest, err := newAccountToken()
	if err != nil || len(token)!=43 {
		t.Fatal("secure account token unavailable")
	}
	second, _, err := newAccountToken()
	if err != nil || second==token {
		t.Fatal("tokens must be independent")
	}
	actual, ok := tokenDigest(token)
	if !ok || actual!=digest {
		t.Fatal("token digest mismatch")
	}
	if _,ok:=tokenDigest(token+"=");ok {t.Fatal("noncanonical token accepted")}
	for _, value:=range []string{"short",strings.Repeat("x",73)} {
		if validNewPassword(value) {t.Fatal("invalid password accepted")}
	}
	if !validNewPassword("test-only-password") {t.Fatal("valid password rejected")}
}

func accountTestPool(t *testing.T) (*pgxpool.Pool,*pgxpool.Pool,string) {
	t.Helper()
	url:=os.Getenv("TEST_DATABASE_URL")
	if url=="" {t.Skip("TEST_DATABASE_URL is not configured")}
	cfg,err:=pgxpool.ParseConfig(url)
	if err!=nil {t.Fatal(err)}
	cfg.MaxConns=3
	cfg.ConnConfig.DefaultQueryExecMode=pgx.QueryExecModeExec
	admin,err:=pgxpool.NewWithConfig(t.Context(),cfg.Copy())
	if err!=nil {t.Fatal(err)}
	name:=fmt.Sprintf("id7m_accounts_test_%d", time.Now().UnixNano())
	if _,err=admin.Exec(t.Context(),"CREATE SCHEMA "+pgx.Identifier{name}.Sanitize());err!=nil {admin.Close();t.Fatal(err)}
	cfg.ConnConfig.RuntimeParams["search_path"]=name
	pool,err:=pgxpool.NewWithConfig(t.Context(),cfg)
	if err!=nil {admin.Close();t.Fatal(err)}
	t.Cleanup(func(){pool.Close();ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel();_,_ = admin.Exec(ctx,"DROP SCHEMA "+pgx.Identifier{name}.Sanitize()+" CASCADE");admin.Close()})
	if err=database.Migrate(t.Context(),pool);err!=nil {t.Fatal(err)}
	return pool,admin,name
}

func assertAccountRequest(t *testing.T, router http.Handler, method,path,token,body string, want int) string {
	t.Helper()
	result:=authRequest(router,method,path,token,body)
	if result.Code!=want {
		t.Fatalf("%s %s returned %d, want %d: %s",method,path,result.Code,want,result.Body.String())
	}
	return result.Body.String()
}

func TestApprovedAccountsIsolationAndRecovery(t *testing.T) {
	configureAuth(t)
	t.Setenv("CAREER_WORKER_ENABLED","false")
	pool,admin,_:=accountTestPool(t)
	ctx:=t.Context()
	handler:=newRouterWithWorkspaces(ctx,fakeSender,pool,career.New(pool),false).(*siteHandler)
	manager:=handler.workspaces
	if manager==nil {t.Fatal("persisted authentication unavailable")}
	auth:=manager.auth
	mail:=&accountTestMailbox{queue:make(chan accountTestMessage,8)}
	auth.mail=mail.send
	const email="new-admin@example.test"
	const pass="test-only-member-password"
	owner,err:=auth.TabLogin(models.LoginRequest{Email:testEmail,Password:testPassword})
	if err!=nil {t.Fatal(err)}
	assertAccountRequest(t,handler,http.MethodGet,"/auth/registrations","","",401)
	assertAccountRequest(t,handler,http.MethodPost,"/auth/register","",`{"name":"Test member","email":"new-admin@example.test"}`,202)
	mail.next(t,testEmail,"registration request")
	a,err:=auth.accounts.byEmail(ctx,email)
	if err!=nil || a.Status!="pending" || a.Hash!="" {t.Fatal("registration did not remain pending")}
	t.Cleanup(func(){manager.close();clean,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel();_,_=admin.Exec(clean,"DROP SCHEMA IF EXISTS "+pgx.Identifier{a.Workspace}.Sanitize()+" CASCADE")})
	if _,err=auth.TabLogin(models.LoginRequest{Email:email,Password:pass});err==nil {t.Fatal("pending user signed in")}
	if body:=assertAccountRequest(t,handler,http.MethodGet,"/auth/registrations",owner.AccessToken,"",200);!strings.Contains(body,email)||strings.Contains(body,"password_hash")||strings.Contains(body,a.Workspace) {t.Fatal("registration listing incorrect or leaks private fields")}
	decision:=fmt.Sprintf(`{"id":%d,"action":"approve"}`,a.ID)
	assertAccountRequest(t,handler,http.MethodPost,"/auth/registrations/decision",owner.AccessToken,decision,200)
	invite:=mail.next(t,email,"approved")
	_,token,found:=strings.Cut(invite.body,"#activate=")
	if !found {t.Fatal("missing activation link")}
	body,_:=json.Marshal(map[string]string{"token":token,"password":pass})
	assertAccountRequest(t,handler,http.MethodPost,"/auth/reset-password","",string(body),200)
	assertAccountRequest(t,handler,http.MethodPost,"/auth/reset-password","",string(body),400)
	member,err:=auth.TabLogin(models.LoginRequest{Email:email,Password:pass})
	if err!=nil {t.Fatal(err)}
	// Both routes use the verified workspace, never user-supplied IDs.
	assertAccountRequest(t,handler,http.MethodGet,"/auth/registrations",member.AccessToken,"",403)
	assertAccountRequest(t,handler,http.MethodPost,"/auth/registrations/decision",member.AccessToken,decision,403)
	assertAccountRequest(t,handler,http.MethodPost,"/admin/career/resume",owner.AccessToken,`{"content":"owner-private-resume"}`,200)
	if body:=assertAccountRequest(t,handler,http.MethodGet,"/admin/career/resume",member.AccessToken,"",200);strings.Contains(body,"owner-private") {t.Fatal("owner resume leaked")}
	assertAccountRequest(t,handler,http.MethodPost,"/api/v1/admin/career/resume",member.AccessToken,`{"content":"member-private-resume"}`,200)
	if body:=assertAccountRequest(t,handler,http.MethodGet,"/admin/career/resume",owner.AccessToken,"",200);!strings.Contains(body,"owner-private-resume")||strings.Contains(body,"member-private") {t.Fatal("owner data overwritten")}
	if body:=assertAccountRequest(t,handler,http.MethodGet,"/api/v1/admin/career/resume",member.AccessToken,"",200);!strings.Contains(body,"member-private-resume") {t.Fatal("member workspace not persisted")}
	for _,route:=range []string{"tracking","tracking/clear","email-apply","portal-apply","email-apply/resume","email-apply/resume/delete"} {
		assertAccountRequest(t,handler,http.MethodPost,"/admin/career/"+route,member.AccessToken,`{}`,403)
	}
	entry:=manager.entries[a.Workspace]
	var versions int
	if err=entry.pool.QueryRow(ctx,"SELECT count(*) FROM schema_migrations").Scan(&versions);err!=nil||versions!=7 {t.Fatal("tenant schema migration count wrong")}
	var accountTable bool
	if err=entry.pool.QueryRow(ctx,"SELECT to_regclass('id7m_accounts') IS NOT NULL").Scan(&accountTable);err!=nil||accountTable {t.Fatal("tenant search path exposes account database")}
	assertAccountRequest(t,handler,http.MethodPost,"/auth/forgot-password","",`{"email":"admin@example.com"}`,202)
	reset:=mail.next(t,testEmail,"password reset")
	_,resetToken,ok:=strings.Cut(reset.body,"#reset=")
	if !ok {t.Fatal("missing recovery link")}
	newPassword:="replacement-test-password"
	body,_=json.Marshal(map[string]string{"token":resetToken,"password":newPassword})
	assertAccountRequest(t,handler,http.MethodPost,"/auth/reset-password","",string(body),200)
	assertAccountRequest(t,handler,http.MethodGet,"/auth/me",owner.AccessToken,"",401)
	assertAccountRequest(t,handler,http.MethodPost,"/auth/tab/refresh",owner.RefreshToken,"",401)
	// Restart must not re-enable the original environment password.
	restarted,err:=authWithAccounts(pool)
	if err!=nil {t.Fatal(err)}
	if _,err=restarted.TabLogin(models.LoginRequest{Email:testEmail,Password:testPassword});err==nil {t.Fatal("old password restored")}
	if _,err=restarted.TabLogin(models.LoginRequest{Email:testEmail,Password:newPassword});err!=nil {t.Fatal("reset password not persistent")}
	owner,err=auth.TabLogin(models.LoginRequest{Email:testEmail,Password:newPassword})
	if err!=nil {t.Fatal(err)}
	assertAccountRequest(t,handler,http.MethodPost,"/auth/registrations/decision",owner.AccessToken,fmt.Sprintf(`{"id":%d,"action":"block"}`,a.ID),200)
	assertAccountRequest(t,handler,http.MethodGet,"/admin/career/resume",member.AccessToken,"",401)
	if _,err=auth.RefreshTab(member.RefreshToken);err==nil {t.Fatal("blocked user renewed session")}
}

func TestWorkspaceSchemasNeverFallBackToOwner(t *testing.T) {
	owner,admin,_:=accountTestPool(t)
	ctx:=t.Context()
	if _,err:=database.OpenWorkspace(ctx,owner,"public");err==nil {t.Fatal("public accepted as a tenant schema")}
	names:=[]string{}
	for i:=0;i<2;i++ {
		_,digest,err:=newAccountToken()
		if err!=nil {t.Fatal(err)}
		name:=fmt.Sprintf("id7m_%x",digest[:16])
		names=append(names,name)
	}
	first,err:=database.OpenWorkspace(ctx,owner,names[0])
	if err!=nil {t.Fatal(err)}
	defer dropAccountWorkspace(t,admin,first,names[0])
	second,err:=database.OpenWorkspace(ctx,owner,names[1])
	if err!=nil {t.Fatal(err)}
	defer dropAccountWorkspace(t,admin,second,names[1])
	for pool,content:=range map[*pgxpool.Pool]string{owner:"owner",first:"first",second:"second"} {
		if err:=career.New(pool).SaveResume(ctx,content);err!=nil {t.Fatal(err)}
	}
	for pool,content:=range map[*pgxpool.Pool]string{owner:"owner",first:"first",second:"second"} {
		if actual,err:=career.New(pool).Resume(ctx);err!=nil || actual!=content {t.Fatal("workspace data crossed schemas")}
	}
}

func dropAccountWorkspace(t *testing.T,admin,pool *pgxpool.Pool,name string) {
	t.Helper()
	pool.Close()
	ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second)
	defer cancel()
	if _,err:=admin.Exec(ctx,"DROP SCHEMA "+pgx.Identifier{name}.Sanitize()+" CASCADE");err!=nil {t.Error("test workspace cleanup failed")}
}
