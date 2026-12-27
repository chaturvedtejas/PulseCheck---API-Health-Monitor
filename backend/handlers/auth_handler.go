package handlers

import (
	"database/sql"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"pulsecheck/backend/auth"
	"pulsecheck/backend/models"
	"pulsecheck/backend/storage"
)

type AuthHandler struct {
	store  *storage.SQLiteStore
	secret []byte
}

func NewAuthHandler(store *storage.SQLiteStore, secret []byte) *AuthHandler {
	return &AuthHandler{store: store, secret: secret}
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) Register(c *gin.Context) {
	var request credentialsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON request body"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(request.Email))
	if len(email) > 254 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Email must be 254 characters or fewer"})
		return
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a valid email address"})
		return
	}
	if len(request.Password) < 10 || len(request.Password) > 72 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Password must be between 10 and 72 characters"})
		return
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(request.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not securely store password"})
		return
	}
	id, err := generateID()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create account"})
		return
	}
	user := models.User{
		ID: id, Email: email, PasswordHash: passwordHash,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := h.store.CreateUser(user); err != nil {
		if errors.Is(err, storage.ErrEmailExists) {
			c.JSON(http.StatusConflict, gin.H{"error": "An account with this email already exists"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create account"})
		return
	}
	h.respondWithToken(c, user, http.StatusCreated)
}

// unknownUserHash is compared when the email is unknown, so the answer takes as long as for a real account
// and does not reveal which emails are registered.
var unknownUserHash, _ = bcrypt.GenerateFromPassword([]byte("no such account"), bcrypt.DefaultCost)

func (h *AuthHandler) Login(c *gin.Context) {
	var request credentialsRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON request body"})
		return
	}
	user, err := h.store.FindUserByEmail(request.Email)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not sign in; try again later"})
		return
	}
	hash := user.PasswordHash
	if err != nil {
		hash = unknownUserHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(request.Password)) != nil || err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid email or password"})
		return
	}
	h.respondWithToken(c, user, http.StatusOK)
}

func (h *AuthHandler) Me(c *gin.Context) {
	userID := c.GetString(auth.UserIDKey)
	user, err := h.store.FindUserByID(userID)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Account not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (h *AuthHandler) respondWithToken(c *gin.Context, user models.User, status int) {
	token, err := auth.Sign(user.ID, h.secret, 24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create session"})
		return
	}
	c.JSON(status, gin.H{"token": token, "user": user})
}
