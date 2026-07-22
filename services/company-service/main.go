// company-service — a second Go microservice, mirroring FindITQ's company-service.
//
// Beyond the usual (Gin + GORM + Postgres + /health), this one demonstrates a
// core microservices concept the single-service demo couldn't: a **service-to-
// service HTTP call**. When you ask for "enriched" companies, this service calls
// auth-service over HTTP (using the AUTH_SERVICE_URL env var) to check whether
// each company's owner is a known user. That's exactly how the real Go services
// talk to each other via *_SERVICE_URL variables.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type Company struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Name       string    `json:"name"`
	OwnerEmail string    `json:"owner_email"`
	CreatedAt  time.Time `json:"created_at"`
}

var db *gorm.DB

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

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

// authUser mirrors the shape auth-service returns from GET /api/v1/users.
type authUser struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

// fetchKnownEmails calls auth-service and returns the set of emails it knows.
// This is the inter-service call — note we use an env var for the URL, never a
// hardcoded host, so it works in local/UAT/prod unchanged.
func fetchKnownEmails(authURL string) (map[string]bool, error) {
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(authURL + "/api/v1/users")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var payload struct {
		Users []authUser `json:"users"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	known := make(map[string]bool)
	for _, u := range payload.Users {
		known[u.Email] = true
	}
	return known, nil
}

func main() {
	dsn := getenv("DATABASE_URL", "host=localhost user=findiq password=findiq dbname=company_db port=5432 sslmode=disable")
	authURL := getenv("AUTH_SERVICE_URL", "http://localhost:8001")
	port := getenv("PORT", "8002")

	db = connectDB(dsn)
	if err := db.AutoMigrate(&Company{}); err != nil {
		log.Fatalf("migrate failed: %v", err)
	}
	db.FirstOrCreate(&Company{}, Company{Name: "Acme Talent", OwnerEmail: "demo@findiq.test"})

	r := gin.Default()

	r.GET("/health", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err != nil || sqlDB.Ping() != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "service": "company-service"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "healthy", "service": "company-service"})
	})

	r.POST("/api/v1/companies", func(c *gin.Context) {
		var body struct {
			Name       string `json:"name"`
			OwnerEmail string `json:"owner_email"`
		}
		if err := c.BindJSON(&body); err != nil || body.Name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
			return
		}
		company := Company{Name: body.Name, OwnerEmail: body.OwnerEmail}
		db.Create(&company)
		c.JSON(http.StatusCreated, company)
	})

	r.GET("/api/v1/companies", func(c *gin.Context) {
		var companies []Company
		db.Order("id asc").Find(&companies)
		c.JSON(http.StatusOK, gin.H{"companies": companies, "count": len(companies)})
	})

	// The interesting one: enrich each company by asking auth-service whether the
	// owner email is a registered user. Demonstrates a real cross-service call.
	r.GET("/api/v1/companies/enriched", func(c *gin.Context) {
		var companies []Company
		db.Order("id asc").Find(&companies)

		known, err := fetchKnownEmails(authURL)
		if err != nil {
			// Graceful degradation: still return companies, flag the dependency.
			c.JSON(http.StatusOK, gin.H{
				"companies":       companies,
				"auth_reachable":  false,
				"auth_error":      err.Error(),
			})
			return
		}

		type enriched struct {
			Company
			OwnerIsRegistered bool `json:"owner_is_registered"`
		}
		out := make([]enriched, 0, len(companies))
		for _, comp := range companies {
			out = append(out, enriched{Company: comp, OwnerIsRegistered: known[comp.OwnerEmail]})
		}
		c.JSON(http.StatusOK, gin.H{"companies": out, "auth_reachable": true})
	})

	log.Printf("company-service listening on :%s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}
