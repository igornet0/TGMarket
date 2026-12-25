package config

import (
	"log"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	// Server settings
	Port         string
	Environment  string
	Debug        bool
	
	// Database settings
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string
	
	// Redis settings
	RedisHost     string
	RedisPort     string
	RedisPassword string
	RedisDB       int
	
	// JWT settings
	JWTSecret     string
	JWTExpiration int
	
	// Service URLs
	AuthServiceURL     string
	UserServiceURL     string
	ProductServiceURL  string
	CartServiceURL     string
	OrderServiceURL    string
	PaymentServiceURL  string
	InventoryServiceURL string
	DeliveryServiceURL string
	NotificationServiceURL string
	SearchServiceURL   string
	AnalyticsServiceURL string
	AdminServiceURL    string
}

func Load() *Config {
	// Load .env file if exists
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	config := &Config{
		Port:         getEnv("PORT", "8080"),
		Environment:  getEnv("ENVIRONMENT", "development"),
		Debug:        getEnvBool("DEBUG", true),
		
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "postgres"),
		DBPassword: getEnv("DB_PASSWORD", "password"),
		DBName:     getEnv("DB_NAME", "tgmarket"),
		DBSSLMode:  getEnv("DB_SSLMODE", "disable"),
		
		RedisHost:     getEnv("REDIS_HOST", "localhost"),
		RedisPort:     getEnv("REDIS_PORT", "6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       getEnvInt("REDIS_DB", 0),
		
		JWTSecret:     getEnv("JWT_SECRET", "your-secret-key"),
		JWTExpiration: getEnvInt("JWT_EXPIRATION", 3600),
		
		AuthServiceURL:     getEnv("AUTH_SERVICE_URL", "http://localhost:8001"),
		UserServiceURL:     getEnv("USER_SERVICE_URL", "http://localhost:8002"),
		ProductServiceURL:  getEnv("PRODUCT_SERVICE_URL", "http://localhost:8003"),
		CartServiceURL:     getEnv("CART_SERVICE_URL", "http://localhost:8004"),
		OrderServiceURL:    getEnv("ORDER_SERVICE_URL", "http://localhost:8005"),
		PaymentServiceURL:  getEnv("PAYMENT_SERVICE_URL", "http://localhost:8006"),
		InventoryServiceURL: getEnv("INVENTORY_SERVICE_URL", "http://localhost:8007"),
		DeliveryServiceURL: getEnv("DELIVERY_SERVICE_URL", "http://localhost:8008"),
		NotificationServiceURL: getEnv("NOTIFICATION_SERVICE_URL", "http://localhost:8009"),
		SearchServiceURL:   getEnv("SEARCH_SERVICE_URL", "http://localhost:8010"),
		AnalyticsServiceURL: getEnv("ANALYTICS_SERVICE_URL", "http://localhost:8011"),
		AdminServiceURL:    getEnv("ADMIN_SERVICE_URL", "http://localhost:8012"),
	}

	return config
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed
		}
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return defaultValue
}

