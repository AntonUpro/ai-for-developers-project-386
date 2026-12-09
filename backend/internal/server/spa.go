package server

import (
	"net/http"
	"os"
	"path/filepath"
)

// newSPAHandler отдаёт статические файлы из dir, а для неизвестных GET-путей —
// index.html (SPA fallback). Если фронтенд не собран, отвечает 404.
func newSPAHandler(dir string) http.HandlerFunc {
	fileServer := http.FileServer(http.Dir(dir))

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}

		path := filepath.Join(dir, filepath.Clean("/"+r.URL.Path))
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}

		index := filepath.Join(dir, "index.html")
		if _, err := os.Stat(index); err != nil {
			http.Error(w, "frontend is not built", http.StatusNotFound)
			return
		}
		http.ServeFile(w, r, index)
	}
}
