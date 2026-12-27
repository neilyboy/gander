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
	initSuite := flag.Bool("init-suite", false, "initialize an empty controller from JSON on stdin, then exit")
	verifySuite := flag.Bool("verify-suite", false, "check suite integrations without opening any streams")
	checkMesh := flag.Bool("check-playback", false, "read-only ChanMesh connectivity and mapping check")
	monitorOnce := flag.Bool("monitor-once", false, "offline only: run one due household inventory check and exit")
	importPlayer := flag.String("import-player", "", "offline only: register an existing TumbleTV library APK by its SHA-256 digest")
	setupFile := flag.String("setup", "", "offline only: apply a box setup described in a JSON file, then exit")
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
	if *initSuite || *verifySuite {
		if *initSuite {
			if err := initHomeTV(os.Stdin); err != nil {
				log.Fatal(err)
			}
		} else if err := verifyHomeTV(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *monitorOnce {
		if _, err := currentMonitor(); err != nil {
			log.Fatal("household schedule unavailable")
		}
		if dueMonitor() == "" {
			fmt.Println("No household check due")
			return
		}
		monitorStep()
		if dueMonitor() != "" {
			log.Fatal("inventory check still pending")
		}
		fmt.Println("Household check recorded")
		return
	}
	if *importPlayer != "" {
		if !digestPattern.MatchString(*importPlayer) {
			log.Fatal("invalid build digest")
		}
		b, err := inspectBuild(libraryPath(*importPlayer))
		if err != nil || b.Package != "tv.vanilla.live" || b.Digest != *importPlayer {
			log.Fatal("invalid player archive")
		}
		b.Token = ""
		if err = editLedger(func(p *planState) error {
			if _, exists := p.Builds[b.Digest]; !exists && len(p.Builds) >= 30 {
				return fmt.Errorf("library full")
			}
			p.Builds[b.Digest] = b
			return nil
		}); err != nil {
			log.Fatal("could not register build")
		}
		fmt.Println("Registered verified player build", b.Version)
		return
	}
	if *setupFile != "" {
		raw, err := os.ReadFile(*setupFile)
		var req setupRequest
		if err != nil || json.Unmarshal(raw, &req) != nil {
			log.Fatal("could not read the setup file")
		}
		if err := runSetup(req, func(format string, args ...any) { fmt.Printf(format+"\n", args...) }); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *checkMesh {
		s := loadState()
		rows := roomChecks(s)
		active, mapped := 0, 0
		for _, box := range s.Boxes {
			if m, ok := rows[chanmeshUsernameForBox(box, s.ChanMesh)]; ok {
				mapped++
				if m.Watching {
					active++
				}
			}
		}
		fmt.Printf("rooms=%d mapped=%d busy=%d\n", len(s.Boxes), mapped, active)
		if mapped == 0 {
			os.Exit(1)
		}
		return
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
	var handler http.Handler = mux
	if os.Getenv("GANDER_PREVIEW") == "1" {
		handler = previewOnly(mux)
		fmt.Println("Preview: device actions and workers disabled")
	} else {
		go runPlanner()
		go runMonitor()
		go runPlaybackHistory()
	}
	log.Fatal(http.Serve(ln, guard.protect(handler)))
}

func previewOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Gander-Preview", "1")
		path := r.URL.Path
		if path == "/api/preview" {
			writeJSON(w, true)
			return
		}
		if strings.HasPrefix(path, "/api/") && path != "/api/auth" && path != "/api/auth/setup" && path != "/api/auth/login" && path != "/api/auth/logout" && path != "/api/plans" && !(r.Method == "GET" && (path == "/api/state" || path == "/api/operations" || path == "/api/configs" || path == "/api/bloat" || path == "/api/config-adapters")) {
			authErr(w, 403, "Preview only: external connections and live actions are disabled.")
			return
		}
		next.ServeHTTP(w, r)
	})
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
