package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"
)

// User holds information of the username and the password.
// Both are stored in plain text in the config.json file.
type User struct {
	Name            string `json:"name"`
	Password        string `json:"password"`
	UnlimitedUpload bool   `json:"unlimited_upload,omitempty"`
	MaxUploadMB     *int64 `json:"max_upload_mb,omitempty"`
}

// GlobalMaxUploadMB stores the default max upload limit in MB (0 = unlimited).
var GlobalMaxUploadMB int64 = 100

// LogDetailedFail controls whether passwords are logged on failed login attempts.
var LogDetailedFail bool

// LogIP controls whether client IP addresses are logged on login attempts.
var LogIP bool

// Config holds information about the content of the config.json file.
// Path is the path to where the files are stored.
var Config struct {
	Path  string `json:"path"`
	Users []User `json:"users"`
}

// readConfig reads the config.json file into the structs.
func readConfig() error {
	f, err := os.Open("config.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot read configuration file 'config.json':", err)
		if os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, "Please copy 'config.json.example' to 'config.json' and edit it.")
		}
		return err
	}
	defer f.Close()

	decoder := json.NewDecoder(f)
	err = decoder.Decode(&Config)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot decode json configuration file:", err)
		return err
	}
	return nil
}

func main() {
	err := readConfig()
	if err != nil {
		os.Exit(1)
	}

	host := flag.String("host", "", "Host address to bind service on (e.g. 127.0.0.1)")
	port := flag.String("port", "9090", "Port to start service on")
	certFile := flag.String("cert", "", "Path to TLS certificate file (optional)")
	keyFile := flag.String("key", "", "Path to TLS private key file (optional)")
	maxUpload := flag.Int64("max-upload", 100, "Maximum upload size in MB (0 for unlimited)")
	logDetailedFail := flag.Bool("log-detailed-fail", false, "Log submitted passwords on failed login attempts")
	logIP := flag.Bool("log-ip", false, "Log client IP address on successful and failed login attempts")
	flag.Parse()

	GlobalMaxUploadMB = *maxUpload
	LogDetailedFail = *logDetailedFail
	LogIP = *logIP

	// Create directory where files will be saved
	if Config.Path == "" {
		fmt.Println("'Path' is not defined in configuration. Fallback to 'files'")
		Config.Path = "files"
	}

	err = os.MkdirAll(Config.Path, 0750)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Can not create directory: ", err)
		os.Exit(1)
	}

	InitSessionStore()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", indexHandler)
	mux.HandleFunc("POST /login", loginHandler)
	mux.HandleFunc("POST /logout", logoutHandler)
	mux.HandleFunc("GET /userspace", userspaceHandler)
	mux.HandleFunc("POST /upload", uploadHandler)
	mux.HandleFunc("GET /static/", staticHandler)
	mux.HandleFunc("/file/", fileHandler)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)

	bindAddr := *host + ":" + *port

	server := &http.Server{
		Addr:         bindAddr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	stopCleaner := make(chan struct{})
	cleanerTicker := time.NewTicker(30 * time.Minute)
	go func() {
		for {
			select {
			case <-cleanerTicker.C:
				CleanExpiredSessions()
			case <-stopCleaner:
				cleanerTicker.Stop()
				return
			}
		}
	}()

	go func() {
		if *certFile != "" && *keyFile != "" {
			log.Println("Starting to listen with TLS on", bindAddr)
			err = server.ListenAndServeTLS(*certFile, *keyFile)
		} else {
			log.Println("Starting to listen on", bindAddr)
			err = server.ListenAndServe()
		}
		if err != nil && err != http.ErrServerClosed {
			log.Fatal("ListenAndServe: ", err)
		}
	}()

	<-stop
	close(stopCleaner)
	fmt.Println()
	log.Println("dropf shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("Shutdown error: %v\n", err)
	}
	log.Println("dropf stopped")
}
