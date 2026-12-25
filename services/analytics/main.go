package main

import (
	"encoding/json"
	"fmt"
	"log"
	"strconv"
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

// Analytics event types
type AnalyticsEventType string

const (
	PageViewEvent        AnalyticsEventType = "page_view"
	ProductViewEvent     AnalyticsEventType = "product_view"
	AddToCartEvent       AnalyticsEventType = "add_to_cart"
	RemoveFromCartEvent  AnalyticsEventType = "remove_from_cart"
	OrderCreatedEvent    AnalyticsEventType = "order_created"
	OrderCompletedEvent  AnalyticsEventType = "order_completed"
	PaymentCompletedEvent AnalyticsEventType = "payment_completed"
	UserRegistrationEvent AnalyticsEventType = "user_registration"
	UserLoginEvent       AnalyticsEventType = "user_login"
	SearchEvent          AnalyticsEventType = "search"
	CustomEvent          AnalyticsEventType = "custom"
)

// Analytics event
type AnalyticsEvent struct {
	ID          uint              `json:"id" gorm:"primarykey"`
	UserID      *uint             `json:"user_id"`
	SessionID   string            `json:"session_id" gorm:"not null"`
	EventType   AnalyticsEventType `json:"event_type" gorm:"not null"`
	EventName   string            `json:"event_name"`
	Properties  json.RawMessage   `json:"properties"`
	IPAddress   string            `json:"ip_address"`
	UserAgent   string            `json:"user_agent"`
	Referrer    string            `json:"referrer"`
	Timestamp   time.Time         `json:"timestamp" gorm:"not null"`
	CreatedAt   time.Time         `json:"created_at"`
	
	// Relations
	User *models.User `json:"user,omitempty" gorm:"foreignKey:UserID"`
}

// Analytics dashboard data
type DashboardStats struct {
	TotalUsers        int64   `json:"total_users"`
	ActiveUsers       int64   `json:"active_users"`
	NewUsersToday     int64   `json:"new_users_today"`
	TotalOrders       int64   `json:"total_orders"`
	CompletedOrders   int64   `json:"completed_orders"`
	PendingOrders     int64   `json:"pending_orders"`
	TotalRevenue      float64 `json:"total_revenue"`
	TodayRevenue      float64 `json:"today_revenue"`
	AverageOrderValue float64 `json:"average_order_value"`
	TotalProducts     int64   `json:"total_products"`
	ActiveProducts    int64   `json:"active_products"`
	LowStockProducts  int64   `json:"low_stock_products"`
	TotalPageViews    int64   `json:"total_page_views"`
	UniqueVisitors    int64   `json:"unique_visitors"`
	BounceRate        float64 `json:"bounce_rate"`
	ConversionRate    float64 `json:"conversion_rate"`
}

// Revenue analytics
type RevenueAnalytics struct {
	Date         string  `json:"date"`
	Revenue      float64 `json:"revenue"`
	Orders       int64   `json:"orders"`
	AverageOrder float64 `json:"average_order"`
}

// Product analytics
type ProductAnalytics struct {
	ProductID    uint    `json:"product_id"`
	ProductName  string  `json:"product_name"`
	Views        int64   `json:"views"`
	AddToCart    int64   `json:"add_to_cart"`
	Orders       int64   `json:"orders"`
	Revenue      float64 `json:"revenue"`
	ConversionRate float64 `json:"conversion_rate"`
}

// User analytics
type UserAnalytics struct {
	Date         string `json:"date"`
	NewUsers     int64  `json:"new_users"`
	ActiveUsers  int64  `json:"active_users"`
	ReturningUsers int64 `json:"returning_users"`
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
		&AnalyticsEvent{},
		&models.User{},
		&models.Order{},
		&models.Product{},
		&models.CartItem{},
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
	
	// Start background analytics processor
	go processAnalytics()
	
	// Start server
	logger.Printf("Analytics service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Public analytics tracking
	api.Post("/analytics/track", trackEvent)
	
	// Protected routes
	api.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	
	// Analytics routes
	analytics := api.Group("/analytics")
	analytics.Get("/dashboard", getDashboardStats)
	analytics.Get("/revenue", getRevenueAnalytics)
	analytics.Get("/products", getProductAnalytics)
	analytics.Get("/users", getUserAnalytics)
	analytics.Get("/events", getEventAnalytics)
	analytics.Get("/conversion", getConversionAnalytics)
	
	// Admin routes
	admin := api.Group("/admin")
	admin.Use(middleware.AdminMiddleware())
	admin.Get("/analytics/export", exportAnalytics)
	admin.Get("/analytics/reports", getAnalyticsReports)
	admin.Post("/analytics/custom-query", executeCustomQuery)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "analytics",
		})
	})
}

func trackEvent(c *fiber.Ctx) error {
	var req struct {
		EventType   AnalyticsEventType `json:"event_type" validate:"required"`
		EventName   string            `json:"event_name"`
		Properties  json.RawMessage   `json:"properties"`
		SessionID   string            `json:"session_id" validate:"required"`
		UserID      *uint             `json:"user_id"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	event := AnalyticsEvent{
		UserID:     req.UserID,
		SessionID:  req.SessionID,
		EventType:  req.EventType,
		EventName:  req.EventName,
		Properties: req.Properties,
		IPAddress:  c.IP(),
		UserAgent:  c.Get("User-Agent"),
		Referrer:   c.Get("Referer"),
		Timestamp:  time.Now(),
	}
	
	if err := database.DB.Create(&event).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to track event",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Event tracked successfully",
		"event_id": event.ID,
	})
}

func getDashboardStats(c *fiber.Ctx) error {
	var stats DashboardStats
	
	// User statistics
	database.DB.Model(&models.User{}).Count(&stats.TotalUsers)
	database.DB.Model(&models.User{}).Where("is_active = ?", true).Count(&stats.ActiveUsers)
	
	today := time.Now().Truncate(24 * time.Hour)
	database.DB.Model(&models.User{}).Where("created_at >= ?", today).Count(&stats.NewUsersToday)
	
	// Order statistics
	database.DB.Model(&models.Order{}).Count(&stats.TotalOrders)
	database.DB.Model(&models.Order{}).Where("status IN ?", []string{"completed", "delivered"}).Count(&stats.CompletedOrders)
	database.DB.Model(&models.Order{}).Where("status = ?", "pending").Count(&stats.PendingOrders)
	
	// Revenue statistics
	database.DB.Model(&models.Order{}).Where("status IN ?", []string{"completed", "delivered"}).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&stats.TotalRevenue)
	
	database.DB.Model(&models.Order{}).Where("status IN ? AND DATE(created_at) = ?", 
		[]string{"completed", "delivered"}, today.Format("2006-01-02")).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&stats.TodayRevenue)
	
	database.DB.Model(&models.Order{}).Where("status IN ?", []string{"completed", "delivered"}).
		Select("COALESCE(AVG(total_amount), 0)").Scan(&stats.AverageOrderValue)
	
	// Product statistics
	database.DB.Model(&models.Product{}).Count(&stats.TotalProducts)
	database.DB.Model(&models.Product{}).Where("is_active = ?", true).Count(&stats.ActiveProducts)
	
	// Analytics events
	database.DB.Model(&AnalyticsEvent{}).Where("event_type = ?", PageViewEvent).Count(&stats.TotalPageViews)
	
	// Unique visitors (last 24 hours)
	yesterday := time.Now().Add(-24 * time.Hour)
	database.DB.Model(&AnalyticsEvent{}).Where("timestamp >= ?", yesterday).
		Select("COUNT(DISTINCT session_id)").Scan(&stats.UniqueVisitors)
	
	// Calculate bounce rate (simplified)
	var totalSessions int64
	var singlePageSessions int64
	database.DB.Model(&AnalyticsEvent{}).Where("timestamp >= ?", yesterday).
		Select("COUNT(DISTINCT session_id)").Scan(&totalSessions)
	
	// Sessions with only one page view
	database.DB.Raw(`
		SELECT COUNT(*) FROM (
			SELECT session_id FROM analytics_events 
			WHERE timestamp >= ? AND event_type = ?
			GROUP BY session_id 
			HAVING COUNT(*) = 1
		) as single_page_sessions
	`, yesterday, PageViewEvent).Scan(&singlePageSessions)
	
	if totalSessions > 0 {
		stats.BounceRate = float64(singlePageSessions) / float64(totalSessions) * 100
	}
	
	// Calculate conversion rate
	var addToCartEvents int64
	var orderEvents int64
	database.DB.Model(&AnalyticsEvent{}).Where("event_type = ? AND timestamp >= ?", AddToCartEvent, yesterday).Count(&addToCartEvents)
	database.DB.Model(&AnalyticsEvent{}).Where("event_type = ? AND timestamp >= ?", OrderCompletedEvent, yesterday).Count(&orderEvents)
	
	if addToCartEvents > 0 {
		stats.ConversionRate = float64(orderEvents) / float64(addToCartEvents) * 100
	}
	
	return c.JSON(fiber.Map{
		"dashboard_stats": stats,
	})
}

func getRevenueAnalytics(c *fiber.Ctx) error {
	period := c.Query("period", "30d") // 7d, 30d, 90d, 1y
	
	var days int
	switch period {
	case "7d":
		days = 7
	case "30d":
		days = 30
	case "90d":
		days = 90
	case "1y":
		days = 365
	default:
		days = 30
	}
	
	startDate := time.Now().AddDate(0, 0, -days)
	
	var revenueData []RevenueAnalytics
	
	database.DB.Raw(`
		SELECT 
			DATE(created_at) as date,
			COALESCE(SUM(total_amount), 0) as revenue,
			COUNT(*) as orders,
			COALESCE(AVG(total_amount), 0) as average_order
		FROM orders 
		WHERE status IN ? AND created_at >= ?
		GROUP BY DATE(created_at)
		ORDER BY date ASC
	`, []string{"completed", "delivered"}, startDate).Scan(&revenueData)
	
	return c.JSON(fiber.Map{
		"revenue_analytics": revenueData,
		"period": period,
		"days": days,
	})
}

func getProductAnalytics(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	period := c.Query("period", "30d")
	
	var days int
	switch period {
	case "7d":
		days = 7
	case "30d":
		days = 30
	case "90d":
		days = 90
	default:
		days = 30
	}
	
	startDate := time.Now().AddDate(0, 0, -days)
	
	var productAnalytics []ProductAnalytics
	
	database.DB.Raw(`
		SELECT 
			p.id as product_id,
			p.name as product_name,
			COALESCE(SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END), 0) as views,
			COALESCE(SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END), 0) as add_to_cart,
			COALESCE(COUNT(DISTINCT oi.order_id), 0) as orders,
			COALESCE(SUM(oi.price * oi.quantity), 0) as revenue,
			CASE 
				WHEN SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END) > 0 
				THEN (COUNT(DISTINCT oi.order_id)::float / SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END)::float) * 100
				ELSE 0 
			END as conversion_rate
		FROM products p
		LEFT JOIN analytics_events ae ON JSON_EXTRACT(ae.properties, '$.product_id') = p.id AND ae.timestamp >= ?
		LEFT JOIN order_items oi ON oi.product_id = p.id
		LEFT JOIN orders o ON oi.order_id = o.id AND o.created_at >= ? AND o.status IN ?
		GROUP BY p.id, p.name
		ORDER BY revenue DESC
		LIMIT ?
	`, ProductViewEvent, AddToCartEvent, ProductViewEvent, ProductViewEvent, startDate, startDate, []string{"completed", "delivered"}, limit).Scan(&productAnalytics)
	
	return c.JSON(fiber.Map{
		"product_analytics": productAnalytics,
		"period": period,
		"days": days,
	})
}

func getUserAnalytics(c *fiber.Ctx) error {
	period := c.Query("period", "30d")
	
	var days int
	switch period {
	case "7d":
		days = 7
	case "30d":
		days = 30
	case "90d":
		days = 90
	default:
		days = 30
	}
	
	startDate := time.Now().AddDate(0, 0, -days)
	
	var userAnalytics []UserAnalytics
	
	database.DB.Raw(`
		SELECT 
			DATE(created_at) as date,
			COUNT(*) as new_users,
			COUNT(DISTINCT CASE WHEN last_login_at >= created_at THEN id END) as active_users,
			COUNT(DISTINCT CASE WHEN last_login_at > created_at THEN id END) as returning_users
		FROM users
		WHERE created_at >= ?
		GROUP BY DATE(created_at)
		ORDER BY date ASC
	`, startDate).Scan(&userAnalytics)
	
	return c.JSON(fiber.Map{
		"user_analytics": userAnalytics,
		"period": period,
		"days": days,
	})
}

func getEventAnalytics(c *fiber.Ctx) error {
	period := c.Query("period", "7d")
	eventType := c.Query("event_type")
	
	var days int
	switch period {
	case "7d":
		days = 7
	case "30d":
		days = 30
	case "90d":
		days = 90
	default:
		days = 7
	}
	
	startDate := time.Now().AddDate(0, 0, -days)
	
	query := database.DB.Model(&AnalyticsEvent{}).Where("timestamp >= ?", startDate)
	if eventType != "" {
		query = query.Where("event_type = ?", eventType)
	}
	
	var eventStats []struct {
		EventType AnalyticsEventType `json:"event_type"`
		Count     int64              `json:"count"`
		Date      string             `json:"date"`
	}
	
	query.Select("event_type, COUNT(*) as count, DATE(timestamp) as date").
		Group("event_type, DATE(timestamp)").
		Order("date ASC, event_type ASC").
		Scan(&eventStats)
	
	return c.JSON(fiber.Map{
		"event_analytics": eventStats,
		"period": period,
		"days": days,
		"event_type": eventType,
	})
}

func getConversionAnalytics(c *fiber.Ctx) error {
	period := c.Query("period", "30d")
	
	var days int
	switch period {
	case "7d":
		days = 7
	case "30d":
		days = 30
	case "90d":
		days = 90
	default:
		days = 30
	}
	
	startDate := time.Now().AddDate(0, 0, -days)
	
	var conversionData struct {
		TotalVisitors     int64   `json:"total_visitors"`
		TotalPageViews    int64   `json:"total_page_views"`
		ProductViews      int64   `json:"product_views"`
		AddToCart         int64   `json:"add_to_cart"`
		Orders            int64   `json:"orders"`
		CompletedOrders   int64   `json:"completed_orders"`
		Revenue           float64 `json:"revenue"`
		VisitorToCart     float64 `json:"visitor_to_cart"`
		CartToOrder       float64 `json:"cart_to_order"`
		OrderToCompleted  float64 `json:"order_to_completed"`
		OverallConversion float64 `json:"overall_conversion"`
	}
	
	// Get basic counts
	database.DB.Model(&AnalyticsEvent{}).Where("timestamp >= ?", startDate).
		Select("COUNT(DISTINCT session_id)").Scan(&conversionData.TotalVisitors)
	
	database.DB.Model(&AnalyticsEvent{}).Where("event_type = ? AND timestamp >= ?", PageViewEvent, startDate).
		Count(&conversionData.TotalPageViews)
	
	database.DB.Model(&AnalyticsEvent{}).Where("event_type = ? AND timestamp >= ?", ProductViewEvent, startDate).
		Count(&conversionData.ProductViews)
	
	database.DB.Model(&AnalyticsEvent{}).Where("event_type = ? AND timestamp >= ?", AddToCartEvent, startDate).
		Count(&conversionData.AddToCart)
	
	database.DB.Model(&models.Order{}).Where("created_at >= ?", startDate).Count(&conversionData.Orders)
	
	database.DB.Model(&models.Order{}).Where("status IN ? AND created_at >= ?", []string{"completed", "delivered"}, startDate).
		Count(&conversionData.CompletedOrders)
	
	database.DB.Model(&models.Order{}).Where("status IN ? AND created_at >= ?", []string{"completed", "delivered"}, startDate).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&conversionData.Revenue)
	
	// Calculate conversion rates
	if conversionData.TotalVisitors > 0 {
		conversionData.VisitorToCart = float64(conversionData.AddToCart) / float64(conversionData.TotalVisitors) * 100
		conversionData.OverallConversion = float64(conversionData.CompletedOrders) / float64(conversionData.TotalVisitors) * 100
	}
	
	if conversionData.AddToCart > 0 {
		conversionData.CartToOrder = float64(conversionData.Orders) / float64(conversionData.AddToCart) * 100
	}
	
	if conversionData.Orders > 0 {
		conversionData.OrderToCompleted = float64(conversionData.CompletedOrders) / float64(conversionData.Orders) * 100
	}
	
	return c.JSON(fiber.Map{
		"conversion_analytics": conversionData,
		"period": period,
		"days": days,
	})
}

func exportAnalytics(c *fiber.Ctx) error {
	format := c.Query("format", "json") // json, csv
	eventType := c.Query("event_type")
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	
	if startDate == "" {
		startDate = time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	}
	if endDate == "" {
		endDate = time.Now().Format("2006-01-02")
	}
	
	query := database.DB.Model(&AnalyticsEvent{}).Where("DATE(timestamp) BETWEEN ? AND ?", startDate, endDate)
	if eventType != "" {
		query = query.Where("event_type = ?", eventType)
	}
	
	var events []AnalyticsEvent
	if err := query.Preload("User").Find(&events).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to export analytics data",
		})
	}
	
	if format == "csv" {
		// TODO: Implement CSV export
		return c.JSON(fiber.Map{
			"message": "CSV export not implemented yet",
			"events": events,
		})
	}
	
	return c.JSON(fiber.Map{
		"exported_events": events,
		"format": format,
		"start_date": startDate,
		"end_date": endDate,
		"count": len(events),
	})
}

func getAnalyticsReports(c *fiber.Ctx) error {
	reportType := c.Query("type", "summary")
	period := c.Query("period", "30d")
	
	var days int
	switch period {
	case "7d":
		days = 7
	case "30d":
		days = 30
	case "90d":
		days = 90
	default:
		days = 30
	}
	
	startDate := time.Now().AddDate(0, 0, -days)
	
	switch reportType {
	case "summary":
		return getSummaryReport(c, startDate)
	case "revenue":
		return getRevenueReport(c, startDate)
	case "users":
		return getUserReport(c, startDate)
	case "products":
		return getProductReport(c, startDate)
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid report type",
		})
	}
}

func executeCustomQuery(c *fiber.Ctx) error {
	var req struct {
		Query string `json:"query" validate:"required"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// TODO: Implement safe custom query execution
	// This should be restricted to SELECT queries only
	
	return c.JSON(fiber.Map{
		"message": "Custom query execution not implemented yet",
		"query": req.Query,
	})
}

// Report functions
func getSummaryReport(c *fiber.Ctx, startDate time.Time) error {
	var summary struct {
		TotalEvents      int64   `json:"total_events"`
		UniqueUsers      int64   `json:"unique_users"`
		TotalRevenue     float64 `json:"total_revenue"`
		AverageOrderValue float64 `json:"average_order_value"`
		TopEvents        []struct {
			EventType AnalyticsEventType `json:"event_type"`
			Count     int64              `json:"count"`
		} `json:"top_events"`
	}
	
	database.DB.Model(&AnalyticsEvent{}).Where("timestamp >= ?", startDate).Count(&summary.TotalEvents)
	database.DB.Model(&AnalyticsEvent{}).Where("timestamp >= ?", startDate).
		Select("COUNT(DISTINCT user_id)").Scan(&summary.UniqueUsers)
	
	database.DB.Model(&models.Order{}).Where("status IN ? AND created_at >= ?", []string{"completed", "delivered"}, startDate).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&summary.TotalRevenue)
	
	database.DB.Model(&models.Order{}).Where("status IN ? AND created_at >= ?", []string{"completed", "delivered"}, startDate).
		Select("COALESCE(AVG(total_amount), 0)").Scan(&summary.AverageOrderValue)
	
	database.DB.Model(&AnalyticsEvent{}).Where("timestamp >= ?", startDate).
		Select("event_type, COUNT(*) as count").
		Group("event_type").
		Order("count DESC").
		Limit(5).
		Scan(&summary.TopEvents)
	
	return c.JSON(fiber.Map{
		"summary_report": summary,
		"period_start": startDate,
		"period_end": time.Now(),
	})
}

func getRevenueReport(c *fiber.Ctx, startDate time.Time) error {
	var revenueData []struct {
		Date    string  `json:"date"`
		Revenue float64 `json:"revenue"`
		Orders  int64   `json:"orders"`
	}
	
	database.DB.Raw(`
		SELECT 
			DATE(created_at) as date,
			COALESCE(SUM(total_amount), 0) as revenue,
			COUNT(*) as orders
		FROM orders 
		WHERE status IN ? AND created_at >= ?
		GROUP BY DATE(created_at)
		ORDER BY date ASC
	`, []string{"completed", "delivered"}, startDate).Scan(&revenueData)
	
	return c.JSON(fiber.Map{
		"revenue_report": revenueData,
		"period_start": startDate,
		"period_end": time.Now(),
	})
}

func getUserReport(c *fiber.Ctx, startDate time.Time) error {
	var userData []struct {
		Date         string `json:"date"`
		NewUsers     int64  `json:"new_users"`
		ActiveUsers  int64  `json:"active_users"`
		TotalUsers   int64  `json:"total_users"`
	}
	
	database.DB.Raw(`
		SELECT 
			DATE(created_at) as date,
			COUNT(*) as new_users,
			COUNT(CASE WHEN last_login_at >= created_at THEN 1 END) as active_users,
			COUNT(*) OVER (ORDER BY DATE(created_at)) as total_users
		FROM users
		WHERE created_at >= ?
		GROUP BY DATE(created_at)
		ORDER BY date ASC
	`, startDate).Scan(&userData)
	
	return c.JSON(fiber.Map{
		"user_report": userData,
		"period_start": startDate,
		"period_end": time.Now(),
	})
}

func getProductReport(c *fiber.Ctx, startDate time.Time) error {
	var productData []struct {
		ProductID       uint    `json:"product_id"`
		ProductName     string  `json:"product_name"`
		Views           int64   `json:"views"`
		Orders          int64   `json:"orders"`
		Revenue         float64 `json:"revenue"`
		ConversionRate  float64 `json:"conversion_rate"`
	}
	
	database.DB.Raw(`
		SELECT 
			p.id as product_id,
			p.name as product_name,
			COALESCE(SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END), 0) as views,
			COALESCE(COUNT(DISTINCT oi.order_id), 0) as orders,
			COALESCE(SUM(oi.price * oi.quantity), 0) as revenue,
			CASE 
				WHEN SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END) > 0 
				THEN (COUNT(DISTINCT oi.order_id)::float / SUM(CASE WHEN ae.event_type = ? THEN 1 ELSE 0 END)::float) * 100
				ELSE 0 
			END as conversion_rate
		FROM products p
		LEFT JOIN analytics_events ae ON JSON_EXTRACT(ae.properties, '$.product_id') = p.id AND ae.timestamp >= ?
		LEFT JOIN order_items oi ON oi.product_id = p.id
		LEFT JOIN orders o ON oi.order_id = o.id AND o.created_at >= ? AND o.status IN ?
		GROUP BY p.id, p.name
		ORDER BY revenue DESC
	`, ProductViewEvent, ProductViewEvent, ProductViewEvent, startDate, startDate, []string{"completed", "delivered"}).Scan(&productData)
	
	return c.JSON(fiber.Map{
		"product_report": productData,
		"period_start": startDate,
		"period_end": time.Now(),
	})
}

// Background processor
func processAnalytics() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	
	for range ticker.C {
		// TODO: Process analytics data, generate reports, etc.
		log.Println("Processing analytics data...")
	}
}

