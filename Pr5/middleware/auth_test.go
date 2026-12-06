package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const secret = "test-secret"

func makeToken(t *testing.T, key string, ttl time.Duration) string {
	claims := Claims{
		UserID:           7,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl))},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func request(header string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/private", AuthMiddleware(secret), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/private", nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestWithoutToken(t *testing.T) {
	if w := request(""); w.Code != http.StatusUnauthorized {
		t.Errorf("отримано %d, очікувалось 401", w.Code)
	}
}

func TestInvalidToken(t *testing.T) {
	if w := request("Bearer abc.def.ghi"); w.Code != http.StatusUnauthorized {
		t.Errorf("отримано %d, очікувалось 401", w.Code)
	}
}

func TestWrongPrefix(t *testing.T) {
	if w := request("Token " + makeToken(t, secret, time.Hour)); w.Code != http.StatusUnauthorized {
		t.Errorf("отримано %d, очікувалось 401", w.Code)
	}
}

func TestExpiredToken(t *testing.T) {
	if w := request("Bearer " + makeToken(t, secret, -time.Minute)); w.Code != http.StatusUnauthorized {
		t.Errorf("отримано %d, очікувалось 401", w.Code)
	}
}

func TestWrongSecret(t *testing.T) {
	if w := request("Bearer " + makeToken(t, "other", time.Hour)); w.Code != http.StatusUnauthorized {
		t.Errorf("отримано %d, очікувалось 401", w.Code)
	}
}

func TestValidToken(t *testing.T) {
	if w := request("Bearer " + makeToken(t, secret, time.Hour)); w.Code != http.StatusOK {
		t.Errorf("отримано %d, очікувалось 200", w.Code)
	}
}
