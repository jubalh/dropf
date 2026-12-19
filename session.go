package main

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"sync"
)

// SessionStore stores a session, mapping ID and username.
var SessionStore map[string]string
var sessionMu sync.RWMutex

// CookieName is the name our cookie will have
const CookieName string = "dropf"

// InitSessionStore initializes the store of the cookies.
func InitSessionStore() {
	SessionStore = make(map[string]string)
}

// CreateSession creates a new session for a given username.
func CreateSession(username string) (id string) {
	data := make([]byte, 32)
	rand.Read(data)
	id = base64.StdEncoding.EncodeToString(data)

	sessionMu.Lock()
	SessionStore[id] = username
	sessionMu.Unlock()

	return id
}

// DestroySession destroys a session given a session ID.
func DestroySession(id string) {
	sessionMu.Lock()
	delete(SessionStore, id)
	sessionMu.Unlock()
}

// GetUsername returns a username for a given session ID.
func GetUsername(id string) (string, error) {
	sessionMu.RLock()
	user := SessionStore[id]
	sessionMu.RUnlock()

	if user == "" {
		return "", errors.New("No user for ID")
	}
	return user, nil
}

// GetSessionID returns a sessions ID.
func GetSessionID(r *http.Request) (id string, err error) {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return "", fmt.Errorf("No cookie named: %s", CookieName)
	}

	sessionMu.RLock()
	user := SessionStore[cookie.Value]
	sessionMu.RUnlock()

	if user == "" {
		return "", fmt.Errorf("No session for cookie: %s", cookie.Value)
	}
	return cookie.Value, nil
}
