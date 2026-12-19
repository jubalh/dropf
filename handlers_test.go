package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestLoginHandler(t *testing.T) {
	Config.Users = []User{{Name: "admin", Password: "password123"}}
	InitSessionStore()

	// Setup POST form
	form := "name=admin&password=password123"
	req := httptest.NewRequest("POST", "/login", strings.NewReader(form))
	req.Header.Add("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()

	loginHandler(rr, req)

	if rr.Code != http.StatusFound { // 302 Redirect
		t.Errorf("Expected 302 redirect, got %v", rr.Code)
	}

	cookies := rr.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("Expected session cookie")
	}

	if cookies[0].HttpOnly != true {
		t.Errorf("Expected HttpOnly cookie")
	}
}