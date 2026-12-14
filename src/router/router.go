package router

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/rs/cors"

	"github.com/sebastiw/sidan-backend/src/data"
	a "github.com/sebastiw/sidan-backend/src/auth"
	"github.com/sebastiw/sidan-backend/src/config"
	ru "github.com/sebastiw/sidan-backend/src/router_util"
)

type statusWriter struct {
	http.ResponseWriter
	status int
	length int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	n, err := w.ResponseWriter.Write(b)
	w.length += n
	return n, err
}

func LogHTTP(handler http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := statusWriter{ResponseWriter: w}
		handler.ServeHTTP(&sw, r)
		duration := time.Now().Sub(start)
		slog.Debug("http-request",
			slog.String("RequestId",  ru.GetRequestId(r)),
			slog.String("Host",       r.Host),
			slog.Duration("Duration", duration),
			slog.String("RemoteAddr", clientIP(r)),
			slog.String("Method",     r.Method),
			slog.String("RequestURI", r.RequestURI),
			slog.String("Proto",      r.Proto),
			slog.Int("Status",        sw.status),
			slog.Int("ContentLen",    sw.length),
			slog.String("UserAgent",  r.Header.Get("User-Agent")),
		)
	}
}

func nextRequestId() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

func corsHeaders(router http.Handler) http.Handler {
	corsHandler := cors.New(cors.Options{
		AllowedOrigins: []string{
			"https://api.chalmerslosers.com",
			"https://api.chalmerslosers.com:*",
			"https://chalmerslosers.com",
			"https://chalmerslosers.com:*",
			"https://sidan.cl",
			"https://sidan.cl:*",
			"http://localhost",
			"http://localhost:*",
		},
		AllowCredentials: true,
	})
	return corsHandler.Handler(router)
}

func Mux(db data.Database) http.Handler {
	r := mux.NewRouter()

	// Create middleware for protected endpoints
	authMiddleware := a.NewMiddleware(db)

	// Auth handlers (public endpoints)
	authHandler := NewAuthHandler(db)
	r.HandleFunc("/auth/login", authHandler.Login).Methods("GET", "OPTIONS")
	r.HandleFunc("/auth/callback", authHandler.Callback).Methods("GET", "OPTIONS")
	r.HandleFunc("/auth/refresh", authHandler.Token).Methods("POST", "OPTIONS")
	r.HandleFunc("/auth/device/start", authHandler.DeviceStart).Methods("POST", "OPTIONS")
	r.HandleFunc("/auth/device/poll", authHandler.DevicePoll).Methods("POST", "OPTIONS")
	r.HandleFunc("/auth/device/refresh", authHandler.DeviceRefresh).Methods("POST", "OPTIONS")

	// Web auth aliases (preferred paths, /auth/{login,callback,refresh,logout} are deprecated)
	r.HandleFunc("/auth/web/login", authHandler.Login).Methods("GET", "OPTIONS")
	r.HandleFunc("/auth/web/callback", authHandler.Callback).Methods("GET", "OPTIONS")
	r.HandleFunc("/auth/web/refresh", authHandler.Token).Methods("POST", "OPTIONS")
	r.HandleFunc("/auth/password/login", authHandler.PasswordLogin).Methods("POST", "OPTIONS")
	r.HandleFunc("/auth/password/forgot", authHandler.PasswordForgot).Methods("POST", "OPTIONS")
	r.HandleFunc("/auth/password/reset", authHandler.PasswordReset).Methods("POST", "OPTIONS")

	// Auth handlers (authenticated endpoints)
	r.Handle("/auth/session", authMiddleware.RequireAuth(http.HandlerFunc(authHandler.GetSession))).Methods("GET", "OPTIONS")
	r.Handle("/auth/logout", authMiddleware.RequireAuth(http.HandlerFunc(authHandler.Logout))).Methods("POST", "OPTIONS")
	r.Handle("/auth/web/logout", authMiddleware.RequireAuth(http.HandlerFunc(authHandler.Logout))).Methods("POST", "OPTIONS")

	// Start cleanup job (runs every 15 minutes)
	a.StartCleanupJob(db, 15*time.Minute)


	// File endpoints
	fh := FileHandler{}
	fileServer := http.FileServer(http.Dir(config.GetServer().StaticPath))
	r.Handle("/file/image",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteImageScope)(
				http.HandlerFunc(fh.createImageHandler),
			),
		),
	).Methods("POST", "OPTIONS")
	r.PathPrefix("/file/").Handler(http.StripPrefix("/file/", fileServer)).Methods("GET", "OPTIONS")

	// Mail endpoint
	mh := MailHandler{Host: config.GetMail().Host, Port: config.GetMail().Port, Username: config.GetMail().User, Password: config.GetMail().Password}
	r.Handle("/mail",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteEmailScope)(
				http.HandlerFunc(mh.createMailHandler),
			),
		),
	).Methods("POST", "OPTIONS")

	// Entry endpoints
	dbEh := NewEntryHandler(db)
	r.Handle("/db/entries",
		authMiddleware.RequireAuth(http.HandlerFunc(dbEh.createEntryHandler)),
	).Methods("POST", "OPTIONS")
	r.Handle("/db/entries/{id:[0-9]+}",
		authMiddleware.OptionalAuth(http.HandlerFunc(dbEh.readEntryHandler)),
	).Methods("GET", "OPTIONS")
	r.Handle("/db/entries/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.ModifyEntryScope)(
				http.HandlerFunc(dbEh.updateEntryHandler),
			),
		),
	).Methods("PUT", "OPTIONS")
	r.Handle("/db/entries/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.ModifyEntryScope)(
				http.HandlerFunc(dbEh.deleteEntryHandler),
			),
		),
	).Methods("DELETE", "OPTIONS")
	r.Handle("/db/entries",
		authMiddleware.OptionalAuth(http.HandlerFunc(dbEh.readAllEntryHandler)),
	).Methods("GET", "OPTIONS")
	r.Handle("/db/entries/{id:[0-9]+}/like",
		authMiddleware.RequireAuth(
			http.HandlerFunc(dbEh.likeEntryHandler),
		),
	).Methods("POST", "OPTIONS")

	// Member endpoints (with optional auth for read operations)
	dbMh := NewMemberHandler(db)
	r.Handle("/db/members",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteMemberScope)(
				http.HandlerFunc(dbMh.createMemberHandler),
			),
		),
	).Methods("POST", "OPTIONS")
	r.Handle("/db/members/{id:[0-9]+}",
		authMiddleware.OptionalAuth(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Check if authenticated
				scopes := a.GetScopes(r)
				if scopes != nil {
					// Check for read:member scope
					for _, s := range scopes {
						if s == a.ReadMemberScope {
							dbMh.readMemberHandler(w, r)
							return
						}
					}
				}
				// Not authenticated or no scope - return limited data
				dbMh.readMemberUnauthedHandler(w, r)
			}),
		),
	).Methods("GET", "OPTIONS")
	r.Handle("/db/members/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteMemberScope)(
				http.HandlerFunc(dbMh.updateMemberHandler),
			),
		),
	).Methods("PUT", "OPTIONS")
	r.Handle("/db/members/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteMemberScope)(
				http.HandlerFunc(dbMh.deleteMemberHandler),
			),
		),
	).Methods("DELETE", "OPTIONS")
	r.Handle("/db/members",
		authMiddleware.OptionalAuth(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Check if authenticated
				scopes := a.GetScopes(r)
				if scopes != nil {
					// Check for read:member scope
					for _, s := range scopes {
						if s == a.ReadMemberScope {
							dbMh.readAllMemberHandler(w, r)
							return
						}
					}
				}
				// Not authenticated or no scope - return limited data
				dbMh.readAllMemberUnauthedHandler(w, r)
			}),
		),
	).Methods("GET", "OPTIONS")

	// Prospect endpoints (suspects and prospects via status=S|P)
	dbPh := NewProspectHandler(db)
	r.Handle("/db/prospects",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteMemberScope)(
				http.HandlerFunc(dbPh.createProspectHandler),
			),
		),
	).Methods("POST", "OPTIONS")
	r.Handle("/db/prospects/{id:[0-9]+}",
		authMiddleware.OptionalAuth(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Check if authenticated
				scopes := a.GetScopes(r)
				if scopes != nil {
					// Check for read:member scope
					for _, s := range scopes {
						if s == a.ReadMemberScope {
							dbPh.readProspectHandler(w, r)
							return
						}
					}
				}
				dbPh.readProspectUnauthedHandler(w, r)
			}),
		),
	).Methods("GET", "OPTIONS")
	r.Handle("/db/prospects/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteMemberScope)(
				http.HandlerFunc(dbPh.updateProspectHandler),
			),
		),
	).Methods("PUT", "OPTIONS")
	r.Handle("/db/prospects/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteMemberScope)(
				http.HandlerFunc(dbPh.deleteProspectHandler),
			),
		),
	).Methods("DELETE", "OPTIONS")
	r.Handle("/db/prospects",
		authMiddleware.OptionalAuth(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Check if authenticated
				scopes := a.GetScopes(r)
				if scopes != nil {
					// Check for read:member scope
					for _, s := range scopes {
						if s == a.ReadMemberScope {
							dbPh.readAllProspectHandler(w, r)
							return
						}
					}
				}
				dbPh.readAllProspectUnauthedHandler(w, r)
			}),
		),
	).Methods("GET", "OPTIONS")

	// Statistics endpoints
	dbStath := NewStatisticsHandler(db)
	r.HandleFunc("/db/statistics/arr", dbStath.topArrHandler).Methods("GET", "OPTIONS")
	r.HandleFunc("/db/statistics/likes", dbStath.topLikesHandler).Methods("GET", "OPTIONS")
	r.HandleFunc("/db/statistics/enheter", dbStath.topEnheterHandler).Methods("GET", "OPTIONS")

	// Arr endpoints
	dbAh := NewArrHandler(db)
	r.Handle("/db/arr",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteArrScope)(
				http.HandlerFunc(dbAh.createArrHandler),
			),
		),
	).Methods("POST", "OPTIONS")
	r.HandleFunc("/db/arr/{id:[0-9]+}", dbAh.readArrHandler).Methods("GET", "OPTIONS")
	r.Handle("/db/arr/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteArrScope)(
				http.HandlerFunc(dbAh.updateArrHandler),
			),
		),
	).Methods("PUT", "OPTIONS")
	r.Handle("/db/arr/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteArrScope)(
				http.HandlerFunc(dbAh.deleteArrHandler),
			),
		),
	).Methods("DELETE", "OPTIONS")
	r.HandleFunc("/db/arr", dbAh.readAllArrHandler).Methods("GET", "OPTIONS")

	// Article endpoints
	dbArth := NewArticleHandler(db)
	r.Handle("/db/articles",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteArticleScope)(
				http.HandlerFunc(dbArth.createArticleHandler),
			),
		),
	).Methods("POST", "OPTIONS")
	r.HandleFunc("/db/articles/{id:[0-9]+}", dbArth.readArticleHandler).Methods("GET", "OPTIONS")
	r.Handle("/db/articles/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteArticleScope)(
				http.HandlerFunc(dbArth.updateArticleHandler),
			),
		),
	).Methods("PUT", "OPTIONS")
	r.Handle("/db/articles/{id:[0-9]+}",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteArticleScope)(
				http.HandlerFunc(dbArth.deleteArticleHandler),
			),
		),
	).Methods("DELETE", "OPTIONS")
	r.HandleFunc("/db/articles", dbArth.readAllArticleHandler).Methods("GET", "OPTIONS")

	// F-Droid repository endpoints
	// Upload must be registered before the file-server prefix to take precedence
	fdroidH := NewFDroidHandler()
	r.Handle("/repo/fdroid/upload",
		authMiddleware.RequireAuth(
			authMiddleware.RequireScope(a.WriteFDroidScope)(
				http.HandlerFunc(fdroidH.uploadAPKHandler),
			),
		),
	).Methods("POST", "OPTIONS")
	fdroidFileServer := http.FileServer(http.Dir(config.GetFDroid().RepoPath))
	r.PathPrefix("/repo/fdroid/repo/").Handler(
		http.StripPrefix("/repo/fdroid/repo/", fdroidFileServer),
	).Methods("GET", "HEAD")

	// r.HandleFunc("/db", defaultHandler)

	// Explicit root-level static files (whitelist)
	for _, name := range []string{"robots.txt", "favicon.ico"} {
		r.HandleFunc("/"+name, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, config.GetServer().StaticPath+"/"+name)
		}).Methods("GET")
	}

	return corsHeaders(ru.Tracing(nextRequestId)(LogHTTP(r)))
}
