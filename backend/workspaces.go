package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"portfolio/career"
	"portfolio/database"
	"portfolio/middleware"
	"portfolio/utils"
)

type workspaceGuard struct {
	name string
}

func (g workspaceGuard) require(c *gin.Context) {
	claims := getClaims(c)
	if claims == nil || claims.Workspace != g.name || (g.name == "" && !claims.Owner) {
		utils.Error(c, http.StatusForbidden, "Workspace access denied")
		return
	}
	c.Next()
}

type workspaceEntry struct {
	router http.Handler
	pool *pgxpool.Pool
	cancel context.CancelFunc
}

func (e *workspaceEntry) close() {
	e.cancel()
	e.pool.Close()
}

type workspaceManager struct {
	mu sync.Mutex
	ownerPool *pgxpool.Pool
	auth *AuthService
	ctx context.Context
	entries map[string]*workspaceEntry
	unavailable http.Handler
}

func newWorkspaceManager(ctx context.Context, pool *pgxpool.Pool, auth *AuthService) *workspaceManager {
	fallback := gin.New()
	fallback.Use(middleware.CORS(os.Getenv("CONTACT_ALLOWED_ORIGIN")))
	fallback.NoRoute(workspaceUnavailable)
	return &workspaceManager{ownerPool:pool,auth:auth,ctx:ctx,entries:make(map[string]*workspaceEntry),unavailable:fallback}
}

func workspaceUnavailable(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	utils.Error(c,http.StatusServiceUnavailable,"Private workspace unavailable. Retry shortly.")
}

func (m *workspaceManager) get(ctx context.Context, email, name string) (*workspaceEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Recheck active status while holding the same lock used by stop(). A
	// blocked user's outstanding request cannot recreate a stopped worker.
	a, err := m.auth.accounts.byEmail(ctx,email)
	if err != nil || a.Status!="active" || a.Owner || a.Workspace!=name {
		return nil, ErrInvalidToken
	}
	if entry := m.entries[name]; entry!=nil {
		return entry,nil
	}
	pool, err := database.OpenWorkspace(ctx,m.ownerPool,name)
	if err != nil {
		return nil,err
	}
	svc := career.NewWorkspace(pool)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.CORS(os.Getenv("CONTACT_ALLOWED_ORIGIN")))
	router.HandleMethodNotAllowed = true
	router.RedirectTrailingSlash = false
	router.SetTrustedProxies(nil)
	registerWorkspaceRoutes(router.Group(""),m.auth,pool,svc,name)
	router.NoRoute(routeNotFound)
	router.NoMethod(methodNotAllowed)
	workerCtx,cancel := context.WithCancel(m.ctx)
	entry := &workspaceEntry{router:router,pool:pool,cancel:cancel}
	m.entries[name]=entry
	go svc.RunWorker(workerCtx)
	return entry,nil
}

func (m *workspaceManager) stop(name string) {
	m.mu.Lock()
	entry:=m.entries[name]
	delete(m.entries,name)
	m.mu.Unlock()
	if entry!=nil {
		entry.cancel()
		go entry.close()
	}
}

func (m *workspaceManager) restore() {
	ctx,cancel:=context.WithTimeout(m.ctx,20*time.Second)
	list,err:=m.auth.accounts.list(ctx)
	cancel()
	if err!=nil {
		log.Print("ID7M workspace workers could not restore.")
		return
	}
	for _,a:=range list {
		if a.Status!="active" {continue}
		ctx,cancel:=context.WithTimeout(m.ctx,25*time.Second)
		_,err:=m.get(ctx,a.Email,a.Workspace)
		cancel()
		if err!=nil && m.ctx.Err()==nil {log.Print("ID7M workspace worker unavailable.")}
	}
}

func (m *workspaceManager) shutdown() {
	<-m.ctx.Done()
	m.close()
}

func (m *workspaceManager) close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name,entry:=range m.entries {
		entry.close()
		delete(m.entries,name)
	}
}

// Route only a verified non-owner to the account's server-derived schema.
// The tenant router independently authenticates and checks its workspace guard.
func (h *siteHandler) serveAPI(w http.ResponseWriter,r *http.Request) {
	if h.workspaces!=nil && (r.URL.Path=="/admin" || strings.HasPrefix(r.URL.Path,"/admin/")) && r.Method!=http.MethodOptions {
		header:=strings.Fields(r.Header.Get("Authorization"))
		if len(header)==2 && strings.EqualFold(header[0],"Bearer") {
			claims,err:=h.workspaces.auth.Verify(header[1])
			if err==nil && !claims.Owner {
				ctx,cancel:=context.WithTimeout(r.Context(),25*time.Second)
				entry,getErr:=h.workspaces.get(ctx,claims.Subject,claims.Workspace)
				cancel()
				if getErr!=nil {
					// Fail closed. No owner router for a tenant whose database
					// could not be opened.
					h.workspaces.unavailable.ServeHTTP(w,r)
					return
				}
				entry.router.ServeHTTP(w,r)
				return
			}
		}
	}
	h.api.ServeHTTP(w,r)
}
