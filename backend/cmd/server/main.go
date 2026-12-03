package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"

	"eventer-map-backend/internal/handler"
	"eventer-map-backend/internal/middleware"
	"eventer-map-backend/internal/repository"
	"eventer-map-backend/internal/service"
	"eventer-map-backend/internal/sharepreview"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/awslabs/aws-lambda-go-api-proxy/httpadapter"
)

func main() {
	// 0. Load .env file for local development (supports running from backend/ or workspace root)
	if err := godotenv.Load(); err != nil {
		_ = godotenv.Load("backend/.env")
	}

	// 1. DB Connection
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Println("WARNING: DATABASE_URL is not set. API will fail on DB queries.")
	}

	var db *sql.DB
	if dbURL != "" {
		var err error
		db, err = sql.Open("postgres", dbURL)
		if err != nil {
			log.Fatalf("Failed to open DB: %v", err)
		}
		// Configure connection pool for serverless (AWS Lambda) & NAS DB stability
		db.SetMaxOpenConns(2)
		db.SetMaxIdleConns(1)
		db.SetConnMaxLifetime(5 * time.Minute)
		db.SetConnMaxIdleTime(1 * time.Minute)

		pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = db.PingContext(pingCtx)
		cancel()
		if err != nil {
			if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
				log.Printf("WARNING: Initial DB ping failed in Lambda (will retry on queries): %v", err)
			} else {
				log.Fatalf("Failed to ping DB: %v", err)
			}
		} else {
			log.Println("Successfully connected to the database!")
		}
	}

	// 2. Initialize Repository
	repo := repository.New(db)

	var h http.Handler
	if os.Getenv("SERVER_MODE") == "share-preview" {
		// Crawler-facing share preview pages only (CloudFront /e/* behavior); no API, auth, or CORS.
		mux := http.NewServeMux()
		sharepreview.Register(mux, service.NewEventService(repo, db))
		h = middleware.Logger(mux)
	} else {
		if err := service.CheckJWTSecret(); err != nil {
			log.Fatalf("Refusing to start: %v", err)
		}

		// 3. Initialize Services
		services := service.NewServices(repo, db)

		// 4. Initialize Handler (implements ServerInterface)
		apiHandler := handler.NewServer(services)

		// 5. Setup Router (ServeMux)
		mux := http.NewServeMux()

		// 6. Register oapi-codegen Handlers
		handler.HandlerFromMux(apiHandler, mux)

		// 7. Wrap with Middlewares
		h = mux
		h = middleware.AuthMiddleware(h)
		if db != nil {
			h = middleware.DBUnavailable(db)(h)
		}
		h = middleware.CORS(h)
		h = middleware.Logger(h)
	}

	// 8. Start Server (Local vs Lambda)
	if os.Getenv("ENV") == "local" || os.Getenv("AWS_LAMBDA_FUNCTION_NAME") == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		log.Printf("Starting local development server on port %s...", port)
		log.Fatal(http.ListenAndServe(":"+port, h))
	} else {
		// Start AWS Lambda Proxy
		lambda.Start(lambdaHandler(h))
	}
}

// lambdaHandler serves payload format 2.0 events (API Gateway HTTP API and Lambda Function URLs).
func lambdaHandler(h http.Handler) func(context.Context, events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error) {
	return httpadapter.NewV2(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The adapter splits comma-separated headers, which would leave Header.Get with only the first language.
		if langs := r.Header.Values("Accept-Language"); len(langs) > 1 {
			r.Header.Set("Accept-Language", strings.Join(langs, ","))
		}
		h.ServeHTTP(w, r)
	})).ProxyWithContext
}
