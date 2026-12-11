package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed web/dist
var webFS embed.FS

//go:embed bloat.txt
var bloatTxt string

var dataDir string
var httpc = &http.Client{Timeout: 30 * time.Second}

func main() {
	listen := flag.String("listen", "0.0.0.0", "address to listen on")
	port := flag.Int("port", 8780, "port to listen on")
	flag.StringVar(&dataDir, "data", os.Getenv("GANDER_DATA"), "folder for state, adb, downloads, backups, and config artifacts")
	resetPassword := flag.Bool("reset-password", false, "forget the console password")
	flag.Parse()

	if dataDir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			base, _ = os.UserHomeDir()
		}
		dataDir = filepath.Join(base, "gander")
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatal(err)
	}
	if *resetPassword {
		if err := os.Remove(filepath.Join(dataDir, "auth.json")); err != nil && !os.IsNotExist(err) {
			log.Fatal(err)
		}
		fmt.Println("Password cleared. Open Gander from your home network to set a new one.")
		return
	}

	guard := newAuth(dataDir)
	mux := http.NewServeMux()
	guard.register(mux)
	registerAPI(mux)

	dist, err := fs.Sub(webFS, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", spaHandler(dist))

	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", *listen, *port))
	if err != nil {
		log.Fatal(err)
	}
	url := fmt.Sprintf("http://%s:%d/", lanIP(*listen), ln.Addr().(*net.TCPAddr).Port)
	fmt.Println("Gander is running:")
	fmt.Println("  " + url)
	fmt.Println("State is saved in", dataDir)
	log.Fatal(http.Serve(ln, guard.protect(mux)))
}

func spaHandler(root fs.FS) http.Handler {
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(filepath.Clean("/"+r.URL.Path), "/")
		if p == "" || p == "." {
			p = "index.html"
		}
		if f, err := root.Open(p); err == nil {
			_ = f.Close()
			files.ServeHTTP(w, r)
			return
		}
		r.URL.Path = "/"
		files.ServeHTTP(w, r)
	})
}

func lanIP(listen string) string {
	if listen == "127.0.0.1" || listen == "localhost" {
		return "127.0.0.1"
	}
	c, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return "127.0.0.1"
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

type bloatPkg struct {
	Package string `json:"package"`
	Label   string `json:"label"`
	Kind    string `json:"kind,omitempty"`
}

func bloatList() []bloatPkg {
	var out []bloatPkg
	for _, line := range strings.Split(bloatTxt, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		pkg, label, _ := strings.Cut(line, "|")
		out = append(out, bloatPkg{Package: strings.TrimSpace(pkg), Label: strings.TrimSpace(label)})
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
