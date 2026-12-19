package main

import (
	"bytes"
	"context"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPathTraversalPrevention(t *testing.T) {
	// Setup test environment
	Config.Path = t.TempDir()
	username := "testuser"
	Config.Users = []User{{Name: username, Password: "password"}}
	InitSessionStore()
	os.Mkdir(filepath.Join(Config.Path, username), 0750)

	// Create test file inside user dir
	testFilePath := filepath.Join(Config.Path, username, "safe.txt")
	os.WriteFile(testFilePath, []byte("hello"), 0644)

	// Create a session for the user
	sessionID := CreateSession(username)

	// Test case 1: View a safe file
	req := httptest.NewRequest("GET", "/file/view/"+username+"/safe.txt", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: sessionID})
	rr := httptest.NewRecorder()
	
	fileHandler(rr, req)
	
	if rr.Code != http.StatusOK {
		t.Errorf("Expected status OK, got %v", rr.Code)
	}

	// Test case 2: Attempt path traversal view
	reqTraversal := httptest.NewRequest("GET", "/file/view/"+username+"/../../etc/passwd", nil)
	reqTraversal.AddCookie(&http.Cookie{Name: CookieName, Value: sessionID})
	rrTraversal := httptest.NewRecorder()
	
	fileHandler(rrTraversal, reqTraversal)
	
	// Since filepath.Base is used, "passwd" will be extracted. 
	// As "passwd" doesn't exist in the user's dir, it returns 404 (Not Found)
	// Or it fails gracefully. Let's verify it doesn't serve the traversal.
	if rrTraversal.Code == http.StatusOK {
		t.Errorf("Expected failure for traversal, got %v", rrTraversal.Code)
	}
}

func TestFileDelete(t *testing.T) {
	Config.Path = t.TempDir()
	username := "testuser"
	Config.Users = []User{{Name: username, Password: "password"}}
	InitSessionStore()
	os.MkdirAll(filepath.Join(Config.Path, username), 0750)

	testFilePath := filepath.Join(Config.Path, username, "to_delete.txt")
	os.WriteFile(testFilePath, []byte("delete me"), 0644)

	sessionID := CreateSession(username)

	// Delete existing file
	req := httptest.NewRequest("POST", "/file/delete/"+username+"/to_delete.txt", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: sessionID})
	rr := httptest.NewRecorder()
	fileHandler(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("Expected 302 redirect after delete, got %v", rr.Code)
	}

	if _, err := os.Stat(testFilePath); !os.IsNotExist(err) {
		t.Errorf("Expected file to be deleted from disk")
	}

	// Delete non-existent file (should gracefully handle without error)
	req2 := httptest.NewRequest("POST", "/file/delete/"+username+"/already_gone.txt", nil)
	req2.AddCookie(&http.Cookie{Name: CookieName, Value: sessionID})
	rr2 := httptest.NewRecorder()
	fileHandler(rr2, req2)

	if rr2.Code != http.StatusFound {
		t.Errorf("Expected 302 redirect when deleting non-existent file, got %v", rr2.Code)
	}
}

func TestLoginHandler(t *testing.T) {
	Config.Users = []User{
		{Name: "alice", Password: "secret_alice"},
		{Name: "bob", Password: "secret_bob"},
	}
	InitSessionStore()

	// Logging in as the second user (bob)
	form := "name=bob&password=secret_bob"
	req := httptest.NewRequest("POST", "/login", strings.NewReader(form))
	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	loginHandler(rr, req)

	if rr.Code != http.StatusFound { // 302 Redirect
		t.Errorf("Expected 302 redirect, got %v", rr.Code)
	}

	if loc := rr.Header().Get("Location"); loc != "/userspace" {
		t.Errorf("Expected redirect to /userspace, got %v", loc)
	}

	cookies := rr.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("Expected session cookie")
	}

	if cookies[0].HttpOnly != true {
		t.Errorf("Expected HttpOnly cookie")
	}

	// Logging in as non-existent user should redirect to /
	formBad := "name=nonexistent&password=wrong"
	reqBad := httptest.NewRequest("POST", "/login", strings.NewReader(formBad))
	reqBad.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	rrBad := httptest.NewRecorder()

	loginHandler(rrBad, reqBad)

	if loc := rrBad.Header().Get("Location"); loc != "/" {
		t.Errorf("Expected redirect to / for bad user, got %v", loc)
	}
}

func TestLogDetailedFail(t *testing.T) {
	Config.Users = []User{{Name: "alice", Password: "correct_password"}}
	InitSessionStore()

	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	LogDetailedFail = true
	defer func() { LogDetailedFail = false }()

	// Test wrong password
	formWrong := "name=alice&password=wrong_attempt"
	req := httptest.NewRequest("POST", "/login", strings.NewReader(formWrong))
	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	loginHandler(rr, req)

	if !strings.Contains(buf.String(), `password: "wrong_attempt"`) {
		t.Errorf("Expected detailed password in log output, got: %s", buf.String())
	}

	buf.Reset()

	// Test non-existent user
	formNonExistent := "name=stranger&password=secret"
	reqNonExistent := httptest.NewRequest("POST", "/login", strings.NewReader(formNonExistent))
	reqNonExistent.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	rrNonExistent := httptest.NewRecorder()
	loginHandler(rrNonExistent, reqNonExistent)

	if !strings.Contains(buf.String(), `password: "secret"`) {
		t.Errorf("Expected detailed password in log output for non-existent user, got: %s", buf.String())
	}
}

func TestLogIP(t *testing.T) {
	Config.Users = []User{{Name: "alice", Password: "correct_password"}}
	InitSessionStore()

	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	LogIP = true
	defer func() { LogIP = false }()

	// Successful login with X-Real-IP
	formOK := "name=alice&password=correct_password"
	reqOK := httptest.NewRequest("POST", "/login", strings.NewReader(formOK))
	reqOK.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	reqOK.Header.Add("X-Real-IP", "203.0.113.195")
	rrOK := httptest.NewRecorder()
	loginHandler(rrOK, reqOK)

	if !strings.Contains(buf.String(), "(ip: 203.0.113.195)") {
		t.Errorf("Expected IP in successful login log, got: %s", buf.String())
	}

	buf.Reset()

	// Failed login with X-Forwarded-For
	formFail := "name=alice&password=wrong"
	reqFail := httptest.NewRequest("POST", "/login", strings.NewReader(formFail))
	reqFail.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	reqFail.Header.Add("X-Forwarded-For", "198.51.100.42, 10.0.0.1")
	rrFail := httptest.NewRecorder()
	loginHandler(rrFail, reqFail)

	if !strings.Contains(buf.String(), "(ip: 198.51.100.42)") {
		t.Errorf("Expected client IP in failed login log, got: %s", buf.String())
	}
}

func TestSessionExpiration(t *testing.T) {
	InitSessionStore()
	username := "testuser"
	id := CreateSession(username)

	// Verify active session works
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: id})
	retrievedID, err := GetSessionID(req)
	if err != nil || retrievedID != id {
		t.Fatalf("Expected valid session, got err: %v", err)
	}

	// Artificially expire session by moving LastSeen back 4 hours
	sessionMu.Lock()
	sess := SessionStore[id]
	sess.LastSeen = time.Now().Add(-4 * time.Hour)
	SessionStore[id] = sess
	sessionMu.Unlock()

	// Verify GetSessionID rejects expired session
	_, err = GetSessionID(req)
	if err == nil {
		t.Errorf("Expected error for expired session, got nil")
	}

	// Verify session was removed from store
	sessionMu.RLock()
	_, exists := SessionStore[id]
	sessionMu.RUnlock()
	if exists {
		t.Errorf("Expected expired session to be removed from store")
	}
}

func TestFormatFileSize(t *testing.T) {
	tests := []struct {
		bytes    int64
		expected string
	}{
		{0, "0 B"},
		{500, "500 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{1048576, "1.0 MB"},
		{15728640, "15.0 MB"},
		{1073741824, "1.0 GB"},
	}

	for _, tc := range tests {
		got := formatFileSize(tc.bytes)
		if got != tc.expected {
			t.Errorf("formatFileSize(%d) = %q, want %q", tc.bytes, got, tc.expected)
		}
	}
}

func TestGetUserMaxUploadBytes(t *testing.T) {
	fifty := int64(50)
	Config.Users = []User{
		{Name: "unlimited_user", UnlimitedUpload: true},
		{Name: "custom_user", MaxUploadMB: &fifty},
		{Name: "default_user"},
	}

	GlobalMaxUploadMB = 100

	if bytes := getUserMaxUploadBytes("unlimited_user"); bytes != 0 {
		t.Errorf("Expected 0 (unlimited) for unlimited_user, got %d", bytes)
	}

	if bytes := getUserMaxUploadBytes("custom_user"); bytes != 50<<20 {
		t.Errorf("Expected %d for custom_user, got %d", 50<<20, bytes)
	}

	if bytes := getUserMaxUploadBytes("default_user"); bytes != 100<<20 {
		t.Errorf("Expected %d for default_user, got %d", 100<<20, bytes)
	}

	// Test global unlimited
	GlobalMaxUploadMB = 0
	if bytes := getUserMaxUploadBytes("default_user"); bytes != 0 {
		t.Errorf("Expected 0 (unlimited) for default_user when GlobalMaxUploadMB=0, got %d", bytes)
	}
}

func TestUploadHandler(t *testing.T) {
	Config.Path = t.TempDir()
	username := "testuser"
	Config.Users = []User{{Name: username, Password: "password"}}
	InitSessionStore()

	sessionID := CreateSession(username)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("ufiles", "uploaded_doc.txt")
	if err != nil {
		t.Fatalf("Failed to create form file: %v", err)
	}
	part.Write([]byte("file content here"))
	writer.Close()

	req := httptest.NewRequest("POST", "/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: CookieName, Value: sessionID})
	rr := httptest.NewRecorder()

	uploadHandler(rr, req)

	if rr.Code != http.StatusFound {
		t.Errorf("Expected 302 redirect after upload, got %v", rr.Code)
	}

	savedFile := filepath.Join(Config.Path, username, "uploaded_doc.txt")
	content, err := os.ReadFile(savedFile)
	if err != nil {
		t.Fatalf("Expected uploaded file to exist on disk: %v", err)
	}
	if string(content) != "file content here" {
		t.Errorf("Unexpected file content: %s", string(content))
	}
}

func TestUploadCanceled(t *testing.T) {
	Config.Path = t.TempDir()
	username := "testuser"
	Config.Users = []User{{Name: username, Password: "password"}}
	InitSessionStore()

	sessionID := CreateSession(username)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // simulate aborted request

	var body bytes.Buffer
	req := httptest.NewRequest("POST", "/upload", &body).WithContext(ctx)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=missing")
	req.AddCookie(&http.Cookie{Name: CookieName, Value: sessionID})
	rr := httptest.NewRecorder()

	uploadHandler(rr, req)

	if rr.Code == http.StatusInternalServerError {
		t.Errorf("Unexpected 500 error on canceled upload")
	}
}