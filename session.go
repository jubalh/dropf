package main

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Session represents an authenticated user session with a timestamp.
type Session struct {
	Username string
	LastSeen time.Time
}

// SessionTTL defines the inactivity duration before a session expires.
const SessionTTL = 3 * time.Hour

// SessionStore stores sessions, mapping ID to Session struct.
var SessionStore map[string]Session
var sessionMu sync.RWMutex

// CookieName is the name our cookie will have
const CookieName string = "dropf"

// InitSessionStore initializes the store of the cookies.
func InitSessionStore() {
	SessionStore = make(map[string]Session)
}

// CreateSession creates a new session for a given username.
func CreateSession(username string) (id string) {
	data := make([]byte, 32)
	rand.Read(data)
	id = base64.StdEncoding.EncodeToString(data)

	sessionMu.Lock()
	SessionStore[id] = Session{
		Username: username,
		LastSeen: time.Now(),
	}
	sessionMu.Unlock()

	return id
}

// DestroySession destroys a session given a session ID.
func DestroySession(id string) {
	sessionMu.Lock()
	delete(SessionStore, id)
	sessionMu.Unlock()
}

// GetUsername returns a username for a given session ID if not expired.
func GetUsername(id string) (string, error) {
	sessionMu.RLock()
	sess, ok := SessionStore[id]
	sessionMu.RUnlock()

	if !ok || time.Since(sess.LastSeen) > SessionTTL {
		return "", errors.New("No user for ID")
	}
	return sess.Username, nil
}

// GetSessionID returns a session ID, verifying it hasn't expired and updating LastSeen.
func GetSessionID(r *http.Request) (id string, err error) {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return "", fmt.Errorf("No cookie named: %s", CookieName)
	}

	sessionMu.Lock()
	defer sessionMu.Unlock()

	sess, ok := SessionStore[cookie.Value]
	if !ok {
		return "", fmt.Errorf("No session for cookie: %s", cookie.Value)
	}

	if time.Since(sess.LastSeen) > SessionTTL {
		delete(SessionStore, cookie.Value)
		return "", fmt.Errorf("Session expired for cookie: %s", cookie.Value)
	}

	// Slide expiration window on interaction
	sess.LastSeen = time.Now()
	SessionStore[cookie.Value] = sess

	return cookie.Value, nil
}

// CleanExpiredSessions removes all sessions that exceeded SessionTTL.
func CleanExpiredSessions() {
	sessionMu.Lock()
	defer sessionMu.Unlock()

	now := time.Now()
	for id, sess := range SessionStore {
		if now.Sub(sess.LastSeen) > SessionTTL {
			delete(SessionStore, id)
		}
	}
}
