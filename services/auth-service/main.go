// auth-service — a tiny stand-in for FindITQ's Go microservices.
// It shows the shape you'll meet in the real repo: Gin router, GORM + Postgres,
// a /health endpoint for the pipeline to probe, and a JWT signed with a secret
// that must be injected at runtime (never baked into the image).
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// User is our single table. GORM AutoMigrate creates it on startup — the same
// additive, auto-migrate approach the real services use.
type User struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Email     string    `gorm:"uniqueIndex" json:"email"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

var db *gorm.DB

// getenv returns the env var or a fallback — handy for local defaults.
func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// connectDB retries a few times because in Docker the DB may still be booting.
func connectDB(dsn string) *gorm.DB {
	for attempt := 1; attempt <= 10; attempt++ {
		conn, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
		if err == nil {
			return conn
		}
		log.Printf("db not ready (attempt %d/10): %v", attempt, err)
		time.Sleep(3 * time.Second)
	}
	log.Fatal("could not connect to database after 10 attempts")
	return nil
}

func main() {
	dsn := getenv("DATABASE_URL", "host=localhost user=findiq password=findiq dbname=auth_db port=5432 sslmode=disable")
	jwtSecret := getenv("JWT_SECRET", "dev-only-insecure-secret")
	port := getenv("PORT", "8001")

	db = connectDB(dsn)
	if err := db.AutoMigrate(&User{}); err != nil {
		log.Fatalf("migrate failed: %v", err)
	}

	// Seed one demo user so login works out of the box.
	db.FirstOrCreate(&User{}, User{Email: "demo@findiq.test", Name: "Demo User"})

	r := gin.Default()

	// The pipeline's health check hits this. Keep it cheap and honest.
	r.GET("/health", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil || sqlDB.Ping() != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "service": "auth-service"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "auth-service"})
	})

	// POST /api/v1/login {"email": "..."} -> { token }
	// Real FindITQ uses Clerk; here we sign our own JWT to teach the JWT_SECRET
	// secret-management flow without external dependencies.
	r.POST("/api/v1/login", func(c *gin.Context) {
		var body struct {
			Email string `json:"email"`
		}
		if err := c.BindJSON(&body); err != nil || body.Email == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "email is required"})
			return
		}

		var user User
		// Create-on-first-login to keep the demo frictionless.
		db.FirstOrCreate(&user, User{Email: body.Email})
		if user.Name == "" {
			user.Name = body.Email
			db.Save(&user)
		}

		token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"sub":   user.ID,
			"email": user.Email,
			"exp":   time.Now().Add(24 * time.Hour).Unix(),
		})
		signed, err := token.SignedString([]byte(jwtSecret))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not sign token"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"token": signed, "user": user})
	})

	// GET /api/v1/users -> list (proves DB reads work end to end).
	r.GET("/api/v1/users", func(c *gin.Context) {
		var users []User
		db.Order("id asc").Find(&users)
		c.JSON(http.StatusOK, gin.H{"users": users, "count": len(users)})
	})

	log.Printf("auth-service listening on :%s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}
