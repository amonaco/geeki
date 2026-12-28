// Command geeki runs the Geeki wiki server.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"geeki/internal/api"
	"geeki/internal/store"
)

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func envBool(name string, def bool) bool {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		log.Fatalf("%s must be true or false, got %q", name, v)
	}
	return b
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	google := api.Google{ClientID: os.Getenv("GEEKI_GOOGLE_CLIENT_ID"), ClientSecret: os.Getenv("GEEKI_GOOGLE_CLIENT_SECRET")}
	publicURL := os.Getenv("GEEKI_URL")
	if (google.ClientID != "" || google.ClientSecret != "") && (google.ClientID == "" || google.ClientSecret == "" || publicURL == "") {
		return errors.New("logging in with Google needs all of GEEKI_GOOGLE_CLIENT_ID, GEEKI_GOOGLE_CLIENT_SECRET and GEEKI_URL")
	}

	st, err := store.Open(env("GEEKI_DB", "data/geeki.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	mux := http.NewServeMux()
	mux.Handle("/api/", api.New(st, api.Config{
		SignupEnabled: envBool("GEEKI_SIGNUP", true),
		SecureCookie:  envBool("GEEKI_SECURE_COOKIE", false),
		PublicURL:     publicURL,
		Google:        google,
	}))
	if dir := os.Getenv("GEEKI_WEB_DIR"); dir != "" {
		mux.Handle("/", spa(dir))
	}

	srv := &http.Server{
		Addr:              env("GEEKI_ADDR", "127.0.0.1:8080"),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Printf("geeki listening on http://%s", srv.Addr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// spa serves the built front-end, falling back to index.html for client routes.
func spa(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' https: data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		path := filepath.Join(dir, filepath.FromSlash(filepath.Clean("/"+r.URL.Path)))
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		files.ServeHTTP(w, r)
	})
}
