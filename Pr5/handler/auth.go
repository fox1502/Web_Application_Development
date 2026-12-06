package handler

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"incident-tracker/dto"
	"incident-tracker/middleware"
	"incident-tracker/models"
)

func (h *Handler) RegisterHandler(c *gin.Context) {
	var input dto.RegisterDTO
	if err := c.ShouldBindJSON(&input); err != nil {
		sendBindError(c, err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))

	var existing models.User
	if err := h.DB.Where("email = ?", email).First(&existing).Error; err == nil {
		sendError(c, http.StatusConflict, "User with this email already exists")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		sendError(c, http.StatusBadRequest, "Password is too long")
		return
	}

	user := models.User{Email: email, PasswordHash: string(hash)}
	if err := h.DB.Create(&user).Error; err != nil {
		log.Println("помилка створення користувача:", err)
		sendError(c, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	c.JSON(http.StatusCreated, user)
}

func (h *Handler) LoginHandler(c *gin.Context) {
	var input dto.LoginDTO
	if err := c.ShouldBindJSON(&input); err != nil {
		sendBindError(c, err)
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))

	var user models.User
	if err := h.DB.Where("email = ?", email).First(&user).Error; err != nil {
		sendError(c, http.StatusUnauthorized, "Invalid email or password")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(input.Password)); err != nil {
		sendError(c, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	claims := middleware.Claims{
		UserID: user.ID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(h.JWTSecret))
	if err != nil {
		log.Println("помилка генерації токена:", err)
		sendError(c, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	c.JSON(http.StatusOK, dto.TokenResponse{Token: token})
}
