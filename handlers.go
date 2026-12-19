// handlers.go contains all the HTTP handlers for dropf.
package main

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// File holds information about the uploaded files.
type File struct {
	Name    string
	Size    string
	RawSize int64
	ModTime string
}

// formatFileSize converts byte counts into human-readable strings (B, KB, MB, GB).
func formatFileSize(bytes int64) string {
	if bytes < 0 {
		bytes = 0
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// Filler is a type to fill in the template.
// It holds the infos that one wants in the userspace.
type Filler struct {
	Username string
	Files    []File
}

// executeTemplate loads a basic HTML file and writes it to a writer.
// Which usually should be a http.ResponseWriter.
func executeTemplate(templateName string, writer io.Writer, filler *Filler) {
	t, err := template.ParseFiles("templates/" + templateName)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	err = t.Execute(writer, filler)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}

// indexHandler serves the index Page where a user can login.
func indexHandler(response http.ResponseWriter, request *http.Request) {
	_, err := GetSessionID(request)
	if err == nil {
		http.Redirect(response, request, "/userspace", 302)
		return
	}
	executeTemplate("index.html", response, nil)
}

// getClientIP extracts the client IP address from request headers or RemoteAddr.
func getClientIP(r *http.Request) string {
	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		return strings.TrimSpace(realIP)
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
			return strings.TrimSpace(parts[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// loginHandler is used to log the user in.
func loginHandler(response http.ResponseWriter, request *http.Request) {
	name := request.FormValue("name")
	password := request.FormValue("password")

	ipInfo := ""
	if LogIP {
		ipInfo = fmt.Sprintf(" (ip: %s)", getClientIP(request))
	}

	var matchedUser *User
	for _, u := range Config.Users {
		if u.Name == name {
			matchedUser = &u
			break
		}
	}

	if matchedUser == nil {
		if LogDetailedFail {
			log.Printf("Failed login for non-existent user: %s (password: %q)%s\n", name, password, ipInfo)
		} else {
			log.Printf("Failed login: %s%s\n", name, ipInfo)
		}
		http.Redirect(response, request, "/", 302)
		return
	}

	if matchedUser.Password != password {
		if LogDetailedFail {
			log.Printf("Failed login for user: %s (password: %q)%s\n", name, password, ipInfo)
		} else {
			log.Printf("Failed login for user: %s%s\n", name, ipInfo)
		}
		http.Redirect(response, request, "/", 302)
		return
	}

	id := CreateSession(matchedUser.Name)

	cookie := &http.Cookie{
		Name:     CookieName,
		Value:    id,
		HttpOnly: true,
		Secure:   request.TLS != nil || request.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
		MaxAge:   int(SessionTTL.Seconds()),
	}

	http.SetCookie(response, cookie)
	log.Printf("Logged in as: %s%s\n", matchedUser.Name, ipInfo)
	http.Redirect(response, request, "/userspace", 302)
}

// logoutHandler logs the user out and destroys the cookie.
func logoutHandler(response http.ResponseWriter, request *http.Request) {
	id, err := GetSessionID(request)
	if err == nil {
		user, err := GetUsername(id)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		log.Printf("%s logged out\n", user)
		DestroySession(id)
	}

	http.SetCookie(response, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		HttpOnly: true,
		Path:     "/",
		MaxAge:   -1,
	})
	http.Redirect(response, request, "/", 302)
}

// userspaceHandler shows the users private home area (userspace).
func userspaceHandler(response http.ResponseWriter, request *http.Request) {
	id, err := GetSessionID(request)
	if err != nil {
		http.Redirect(response, request, "/", 302)
		return
	}

	username, err := GetUsername(id)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	f := []File{}

	files, err := os.ReadDir(filepath.Join(Config.Path, username))
	if err != nil {
		fmt.Printf("User %s did not upload any files yet\n", username)
	}

	for _, file := range files {
		if file.IsDir() {
			continue
		}
		info, err := file.Info()
		if err != nil {
			continue
		}
		newf := File{
			Name:    file.Name(),
			Size:    formatFileSize(info.Size()),
			RawSize: info.Size(),
			ModTime: info.ModTime().Format("2006-01-02 10:10"),
		}
		f = append(f, newf)
	}
	filler := &Filler{Files: f, Username: username}

	executeTemplate("userspace.html", response, filler)
}

// getUserMaxUploadBytes returns the max upload limit in bytes for the given user, or 0 if unlimited.
func getUserMaxUploadBytes(username string) int64 {
	for _, u := range Config.Users {
		if u.Name == username {
			if u.UnlimitedUpload {
				return 0
			}
			if u.MaxUploadMB != nil {
				if *u.MaxUploadMB <= 0 {
					return 0
				}
				return *u.MaxUploadMB << 20
			}
			break
		}
	}
	if GlobalMaxUploadMB <= 0 {
		return 0
	}
	return GlobalMaxUploadMB << 20
}

// uploadHandler uploads the file.
func uploadHandler(response http.ResponseWriter, request *http.Request) {
	id, err := GetSessionID(request)
	if err != nil {
		http.Redirect(response, request, "/", 302)
		return
	}

	if request.Method != "POST" {
		http.Redirect(response, request, "/userspace", 302)
		return
	}

	username, err := GetUsername(id)
	// shouldnt happen but always check errors
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	err = os.MkdirAll(filepath.Join(Config.Path, username), 0750)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	maxBytes := getUserMaxUploadBytes(username)
	if maxBytes > 0 {
		request.Body = http.MaxBytesReader(response, request.Body, maxBytes+1024)
		err = request.ParseMultipartForm(maxBytes)
	} else {
		err = request.ParseMultipartForm(32 << 20)
	}
	if err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || errors.Is(err, context.Canceled) || request.Context().Err() != nil || strings.Contains(err.Error(), "unexpected EOF") {
			log.Printf("Upload canceled by user: %s\n", username)
			return
		}
		log.Printf("Upload error for user %s: %v\n", username, err)
		http.Error(response, "Upload too large or failed", http.StatusRequestEntityTooLarge)
		return
	}

	for _, fh := range request.MultipartForm.File["ufiles"] {
		filename := filepath.Base(fh.Filename)
		if filename == "." || filename == "/" || filename == "" {
			continue
		}

		f, err := fh.Open()
		if err != nil {
			fmt.Fprintln(response, "Something went wrong!")
			fmt.Fprintln(os.Stderr, err)
			return
		}

		targetFile := filepath.Join(Config.Path, username, filename)
		output, err := os.Create(targetFile)
		if err != nil {
			f.Close()
			fmt.Fprintln(response, "Something went wrong!")
			fmt.Fprintln(os.Stderr, err)
			return
		}

		_, err = io.Copy(output, f)
		output.Close()
		f.Close()

		if err != nil || request.Context().Err() != nil {
			os.Remove(targetFile)
			log.Printf("Upload interrupted or canceled for file %s by %s: %v\n", filename, username, err)
			return
		}

		log.Printf("Uploaded file: %s by %s", filename, username)
	}
	http.Redirect(response, request, "/userspace", 302)
}

// staticHandler takes care of images and other static files.
func staticHandler(response http.ResponseWriter, request *http.Request) {
	http.StripPrefix("/static/", http.FileServer(http.Dir("static"))).ServeHTTP(response, request)
}

// fileHandler takes care of getting/viewing or deleting a file.
// View request: /file/view/username/filename
// Delete request: /file/delete/username/filename
func fileHandler(response http.ResponseWriter, request *http.Request) {
	id, err := GetSessionID(request)
	if err != nil {
		log.Printf("UNAUTHORIZED: %s requires %s\n", request.RemoteAddr, request.URL.Path)
		fmt.Fprintln(os.Stderr, err)
		http.Redirect(response, request, "/", 302)
		return
	}
	username, err := GetUsername(id)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		http.Redirect(response, request, "/", 302)
		return
	}

	action := ""
	prefix := ""
	if strings.HasPrefix(request.URL.Path, "/file/view/"+username+"/") {
		action = "view"
		prefix = "/file/view/" + username + "/"
	} else if strings.HasPrefix(request.URL.Path, "/file/delete/"+username+"/") {
		action = "delete"
		prefix = "/file/delete/" + username + "/"
	} else {
		log.Printf("UNAUTHORIZED: %s requires %s\n", username, request.URL.Path)
		http.Redirect(response, request, "/", 302)
		return
	}

	filename, err := url.PathUnescape(strings.TrimPrefix(request.URL.Path, prefix))
	if err != nil {
		http.Error(response, "Invalid filename", http.StatusBadRequest)
		return
	}
	filename = filepath.Base(filename)
	if filename == "." || filename == "/" || filename == "" {
		http.Redirect(response, request, "/userspace", 302)
		return
	}

	targetPath := filepath.Join(Config.Path, username, filename)

	if action == "view" {
		if request.Method != "GET" {
			http.Error(response, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		log.Printf("%s views %s\n", username, filename)
		http.ServeFile(response, request, targetPath)
	} else if action == "delete" {
		if request.Method != "POST" {
			http.Error(response, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}

		err = os.Remove(targetPath)
		if err != nil {
			if os.IsNotExist(err) {
				log.Printf("File already deleted or does not exist: %s by %s\n", filename, username)
			} else {
				log.Printf("Error deleting file %s by %s: %v\n", filename, username, err)
			}
		} else {
			log.Printf("Deleted file: %s by %s\n", filename, username)
		}

		http.Redirect(response, request, "/userspace", 302)
	}
}
