package main

import (
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"tgmarket/shared/config"
	"tgmarket/shared/database"
	"tgmarket/shared/logger"
	"tgmarket/shared/middleware"
	"tgmarket/shared/models"
)

// Search index types
type SearchIndexType string

const (
	ProductIndex SearchIndexType = "product"
	CategoryIndex SearchIndexType = "category"
	UserIndex    SearchIndexType = "user"
	OrderIndex   SearchIndexType = "order"
)

// Search filters
type SearchFilters struct {
	CategoryID    *uint    `json:"category_id"`
	PriceMin      *float64 `json:"price_min"`
	PriceMax      *float64 `json:"price_max"`
	Brand         string   `json:"brand"`
	Tags          []string `json:"tags"`
	IsActive      *bool    `json:"is_active"`
	IsDigital     *bool    `json:"is_digital"`
	WeightMin     *float64 `json:"weight_min"`
	WeightMax     *float64 `json:"weight_max"`
	CreatedAfter  *time.Time `json:"created_after"`
	CreatedBefore *time.Time `json:"created_before"`
}

// Search sort options
type SearchSort struct {
	Field string `json:"field"` // name, price, created_at, popularity, rating
	Order string `json:"order"` // asc, desc
}

// Search suggestion
type SearchSuggestion struct {
	ID          uint   `json:"id" gorm:"primarykey"`
	Query       string `json:"query" gorm:"uniqueIndex;not null"`
	Count       int64  `json:"count" gorm:"default:0"`
	LastSearched time.Time `json:"last_searched"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Search analytics
type SearchAnalytics struct {
	ID           uint      `json:"id" gorm:"primarykey"`
	Query        string    `json:"query" gorm:"not null"`
	UserID       *uint     `json:"user_id"`
	ResultsCount int       `json:"results_count"`
	ClickedResult *uint    `json:"clicked_result"`
	SessionID    string    `json:"session_id"`
	IPAddress    string    `json:"ip_address"`
	UserAgent    string    `json:"user_agent"`
	Timestamp    time.Time `json:"timestamp" gorm:"not null"`
	
	// Relations
	User *models.User `json:"user,omitempty" gorm:"foreignKey:UserID"`
}

func main() {
	// Load configuration
	cfg := config.Load()
	
	// Setup logger
	logger := logger.SetupLogger()
	
	// Connect to database
	if err := database.Connect(cfg); err != nil {
		logger.Fatal("Failed to connect to database:", err)
	}
	defer database.Close()
	
	// Run migrations
	if err := database.Migrate(
		&SearchSuggestion{},
		&SearchAnalytics{},
		&models.Product{},
		&models.Category{},
		&models.User{},
		&models.Order{},
	); err != nil {
		logger.Fatal("Failed to run migrations:", err)
	}
	
	// Create Fiber app
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
			}
			return c.Status(code).JSON(fiber.Map{
				"error": err.Error(),
			})
		},
	})
	
	// Middleware
	app.Use(recover.New())
	app.Use(cors.New())
	app.Use(logger.RequestLogger())
	
	// Routes
	setupRoutes(app, cfg)
	
	// Start background indexer
	go indexProducts()
	
	// Start server
	logger.Printf("Search service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Public search routes
	api.Get("/search", search)
	api.Get("/search/suggestions", getSuggestions)
	api.Get("/search/trending", getTrendingSearches)
	
	// Protected routes
	api.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	
	// Search analytics
	analytics := api.Group("/search/analytics")
	analytics.Post("/click", trackSearchClick)
	analytics.Get("/history", getSearchHistory)
	
	// Admin routes
	admin := api.Group("/admin")
	admin.Use(middleware.AdminMiddleware())
	admin.Get("/search/stats", getSearchStats)
	admin.Post("/search/reindex", reindexAll)
	admin.Get("/search/analytics", getAllSearchAnalytics)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "search",
		})
	})
}

func search(c *fiber.Ctx) error {
	query := c.Query("q")
	if query == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Search query is required",
		})
	}
	
	// Parse parameters
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	indexType := c.Query("type", "product")
	
	offset := (page - 1) * limit
	
	// Parse filters
	var filters SearchFilters
	if filterStr := c.Query("filters"); filterStr != "" {
		if err := json.Unmarshal([]byte(filterStr), &filters); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid filters format",
			})
		}
	}
	
	// Parse sort
	var sort SearchSort
	if sortStr := c.Query("sort"); sortStr != "" {
		if err := json.Unmarshal([]byte(sortStr), &sort); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid sort format",
			})
		}
	}
	
	// Track search analytics
	go trackSearchAnalytics(query, c)
	
	// Perform search based on index type
	switch SearchIndexType(indexType) {
	case ProductIndex:
		return searchProducts(c, query, page, limit, offset, filters, sort)
	case CategoryIndex:
		return searchCategories(c, query, page, limit, offset)
	case UserIndex:
		return searchUsers(c, query, page, limit, offset)
	case OrderIndex:
		return searchOrders(c, query, page, limit, offset)
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid index type",
		})
	}
}

func searchProducts(c *fiber.Ctx, query string, page, limit, offset int, filters SearchFilters, sort SearchSort) error {
	// Build search query
	searchQuery := database.DB.Model(&models.Product{})
	
	// Text search
	searchTerms := strings.Fields(strings.ToLower(query))
	for _, term := range searchTerms {
		searchQuery = searchQuery.Where("LOWER(name) LIKE ? OR LOWER(description) LIKE ? OR LOWER(tags) LIKE ? OR LOWER(sku) LIKE ?",
			"%"+term+"%", "%"+term+"%", "%"+term+"%", "%"+term+"%")
	}
	
	// Apply filters
	if filters.CategoryID != nil {
		searchQuery = searchQuery.Where("category_id = ?", *filters.CategoryID)
	}
	if filters.PriceMin != nil {
		searchQuery = searchQuery.Where("price >= ?", *filters.PriceMin)
	}
	if filters.PriceMax != nil {
		searchQuery = searchQuery.Where("price <= ?", *filters.PriceMax)
	}
	if filters.Brand != "" {
		searchQuery = searchQuery.Where("LOWER(tags) LIKE ?", "%"+strings.ToLower(filters.Brand)+"%")
	}
	if filters.IsActive != nil {
		searchQuery = searchQuery.Where("is_active = ?", *filters.IsActive)
	}
	if filters.IsDigital != nil {
		searchQuery = searchQuery.Where("is_digital = ?", *filters.IsDigital)
	}
	if filters.WeightMin != nil {
		searchQuery = searchQuery.Where("weight >= ?", *filters.WeightMin)
	}
	if filters.WeightMax != nil {
		searchQuery = searchQuery.Where("weight <= ?", *filters.WeightMax)
	}
	if filters.CreatedAfter != nil {
		searchQuery = searchQuery.Where("created_at >= ?", *filters.CreatedAfter)
	}
	if filters.CreatedBefore != nil {
		searchQuery = searchQuery.Where("created_at <= ?", *filters.CreatedBefore)
	}
	if len(filters.Tags) > 0 {
		for _, tag := range filters.Tags {
			searchQuery = searchQuery.Where("LOWER(tags) LIKE ?", "%"+strings.ToLower(tag)+"%")
		}
	}
	
	// Apply sorting
	orderBy := "created_at DESC"
	if sort.Field != "" {
		switch sort.Field {
		case "name":
			orderBy = "name"
		case "price":
			orderBy = "price"
		case "created_at":
			orderBy = "created_at"
		case "popularity":
			orderBy = "created_at" // TODO: Implement popularity scoring
		case "rating":
			orderBy = "created_at" // TODO: Implement rating system
		}
		
		if sort.Order == "asc" {
			orderBy += " ASC"
		} else {
			orderBy += " DESC"
		}
	}
	
	var products []models.Product
	var total int64
	
	searchQuery.Count(&total)
	
	if err := searchQuery.Preload("Category").Preload("Images").
		Order(orderBy).
		Offset(offset).Limit(limit).Find(&products).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to search products",
		})
	}
	
	// Update search suggestions
	go updateSearchSuggestion(query)
	
	return c.JSON(fiber.Map{
		"query": query,
		"type": "product",
		"results": products,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
		"filters_applied": filters,
		"sort_applied": sort,
	})
}

func searchCategories(c *fiber.Ctx, query string, page, limit, offset int) error {
	searchTerms := strings.Fields(strings.ToLower(query))
	
	searchQuery := database.DB.Model(&models.Category{})
	for _, term := range searchTerms {
		searchQuery = searchQuery.Where("LOWER(name) LIKE ? OR LOWER(description) LIKE ?",
			"%"+term+"%", "%"+term+"%")
	}
	
	var categories []models.Category
	var total int64
	
	searchQuery.Count(&total)
	
	if err := searchQuery.Where("is_active = ?", true).
		Order("sort_order ASC, name ASC").
		Offset(offset).Limit(limit).Find(&categories).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to search categories",
		})
	}
	
	return c.JSON(fiber.Map{
		"query": query,
		"type": "category",
		"results": categories,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func searchUsers(c *fiber.Ctx, query string, page, limit, offset int) error {
	searchTerms := strings.Fields(strings.ToLower(query))
	
	searchQuery := database.DB.Model(&models.User{})
	for _, term := range searchTerms {
		searchQuery = searchQuery.Where("LOWER(username) LIKE ? OR LOWER(email) LIKE ? OR LOWER(first_name) LIKE ? OR LOWER(last_name) LIKE ?",
			"%"+term+"%", "%"+term+"%", "%"+term+"%", "%"+term+"%")
	}
	
	var users []models.User
	var total int64
	
	searchQuery.Count(&total)
	
	if err := searchQuery.Where("is_active = ?", true).
		Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&users).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to search users",
		})
	}
	
	// Remove sensitive data
	for i := range users {
		users[i].Password = ""
	}
	
	return c.JSON(fiber.Map{
		"query": query,
		"type": "user",
		"results": users,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func searchOrders(c *fiber.Ctx, query string, page, limit, offset int) error {
	userID := c.Locals("user_id").(uint)
	
	searchTerms := strings.Fields(strings.ToLower(query))
	
	searchQuery := database.DB.Model(&models.Order{}).Where("user_id = ?", userID)
	for _, term := range searchTerms {
		searchQuery = searchQuery.Where("LOWER(order_number) LIKE ? OR LOWER(customer_email) LIKE ? OR LOWER(customer_phone) LIKE ?",
			"%"+term+"%", "%"+term+"%", "%"+term+"%")
	}
	
	var orders []models.Order
	var total int64
	
	searchQuery.Count(&total)
	
	if err := searchQuery.Preload("Items.Product").
		Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&orders).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to search orders",
		})
	}
	
	return c.JSON(fiber.Map{
		"query": query,
		"type": "order",
		"results": orders,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getSuggestions(c *fiber.Ctx) error {
	query := c.Query("q")
	limit, _ := strconv.Atoi(c.Query("limit", "10"))
	
	if query == "" {
		return c.JSON(fiber.Map{
			"suggestions": []string{},
		})
	}
	
	var suggestions []SearchSuggestion
	if err := database.DB.Where("LOWER(query) LIKE ?", "%"+strings.ToLower(query)+"%").
		Order("count DESC, last_searched DESC").
		Limit(limit).Find(&suggestions).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch suggestions",
		})
	}
	
	var result []string
	for _, suggestion := range suggestions {
		result = append(result, suggestion.Query)
	}
	
	return c.JSON(fiber.Map{
		"suggestions": result,
	})
}

func getTrendingSearches(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit", "10"))
	days, _ := strconv.Atoi(c.Query("days", "7"))
	
	since := time.Now().AddDate(0, 0, -days)
	
	var suggestions []SearchSuggestion
	if err := database.DB.Where("last_searched >= ?", since).
		Order("count DESC").
		Limit(limit).Find(&suggestions).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch trending searches",
		})
	}
	
	return c.JSON(fiber.Map{
		"trending_searches": suggestions,
	})
}

func trackSearchClick(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var req struct {
		Query        string `json:"query" validate:"required"`
		ClickedResult uint  `json:"clicked_result" validate:"required"`
		SessionID    string `json:"session_id"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	analytics := SearchAnalytics{
		Query:         req.Query,
		UserID:        &userID,
		ClickedResult: &req.ClickedResult,
		SessionID:     req.SessionID,
		IPAddress:     c.IP(),
		UserAgent:     c.Get("User-Agent"),
		Timestamp:     time.Now(),
	}
	
	if err := database.DB.Create(&analytics).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to track search click",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Search click tracked successfully",
	})
}

func getSearchHistory(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	
	offset := (page - 1) * limit
	
	var analytics []SearchAnalytics
	var total int64
	
	database.DB.Model(&SearchAnalytics{}).Where("user_id = ?", userID).Count(&total)
	
	if err := database.DB.Where("user_id = ?", userID).
		Order("timestamp DESC").
		Offset(offset).Limit(limit).Find(&analytics).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch search history",
		})
	}
	
	return c.JSON(fiber.Map{
		"search_history": analytics,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getSearchStats(c *fiber.Ctx) error {
	var stats struct {
		TotalSearches     int64 `json:"total_searches"`
		UniqueQueries     int64 `json:"unique_queries"`
		TopQueries        []SearchSuggestion `json:"top_queries"`
		SearchesToday     int64 `json:"searches_today"`
		SearchesThisWeek  int64 `json:"searches_this_week"`
		SearchesThisMonth int64 `json:"searches_this_month"`
		AverageResults    float64 `json:"average_results"`
	}
	
	// Count total searches
	database.DB.Model(&SearchAnalytics{}).Count(&stats.TotalSearches)
	
	// Count unique queries
	database.DB.Model(&SearchSuggestion{}).Count(&stats.UniqueQueries)
	
	// Get top queries
	database.DB.Order("count DESC").Limit(10).Find(&stats.TopQueries)
	
	// Count searches by time period
	today := time.Now().Truncate(24 * time.Hour)
	weekAgo := today.AddDate(0, 0, -7)
	monthAgo := today.AddDate(0, 0, -30)
	
	database.DB.Model(&SearchAnalytics{}).Where("timestamp >= ?", today).Count(&stats.SearchesToday)
	database.DB.Model(&SearchAnalytics{}).Where("timestamp >= ?", weekAgo).Count(&stats.SearchesThisWeek)
	database.DB.Model(&SearchAnalytics{}).Where("timestamp >= ?", monthAgo).Count(&stats.SearchesThisMonth)
	
	// Calculate average results
	database.DB.Model(&SearchAnalytics{}).Select("AVG(results_count)").Scan(&stats.AverageResults)
	
	return c.JSON(fiber.Map{
		"stats": stats,
	})
}

func reindexAll(c *fiber.Ctx) error {
	// TODO: Implement full reindexing
	go func() {
		log.Println("Starting full reindex...")
		indexProducts()
		log.Println("Full reindex completed")
	}()
	
	return c.JSON(fiber.Map{
		"message": "Reindexing started in background",
	})
}

func getAllSearchAnalytics(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	query := c.Query("query")
	
	offset := (page - 1) * limit
	
	searchQuery := database.DB.Model(&SearchAnalytics{})
	if query != "" {
		searchQuery = searchQuery.Where("query LIKE ?", "%"+query+"%")
	}
	
	var analytics []SearchAnalytics
	var total int64
	
	searchQuery.Count(&total)
	
	if err := searchQuery.Preload("User").
		Order("timestamp DESC").
		Offset(offset).Limit(limit).Find(&analytics).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch search analytics",
		})
	}
	
	return c.JSON(fiber.Map{
		"analytics": analytics,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

// Background functions
func trackSearchAnalytics(query string, c *fiber.Ctx) {
	analytics := SearchAnalytics{
		Query:      query,
		SessionID:  c.Get("X-Request-ID"),
		IPAddress:  c.IP(),
		UserAgent:  c.Get("User-Agent"),
		Timestamp:  time.Now(),
	}
	
	// Try to get user ID if authenticated
	if userID := c.Locals("user_id"); userID != nil {
		userIDUint := userID.(uint)
		analytics.UserID = &userIDUint
	}
	
	database.DB.Create(&analytics)
}

func updateSearchSuggestion(query string) {
	var suggestion SearchSuggestion
	if err := database.DB.Where("query = ?", query).First(&suggestion).Error; err != nil {
		// Create new suggestion
		suggestion = SearchSuggestion{
			Query:        query,
			Count:        1,
			LastSearched: time.Now(),
		}
		database.DB.Create(&suggestion)
	} else {
		// Update existing suggestion
		suggestion.Count++
		suggestion.LastSearched = time.Now()
		database.DB.Save(&suggestion)
	}
}

func indexProducts() {
	// TODO: Implement product indexing for better search performance
	log.Println("Indexing products...")
	
	var products []models.Product
	if err := database.DB.Find(&products).Error; err != nil {
		log.Printf("Failed to fetch products for indexing: %v", err)
		return
	}
	
	log.Printf("Indexed %d products", len(products))
}

