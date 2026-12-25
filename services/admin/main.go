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

// Admin dashboard data
type AdminDashboard struct {
	TotalUsers        int64   `json:"total_users"`
	ActiveUsers       int64   `json:"active_users"`
	NewUsersToday     int64   `json:"new_users_today"`
	TotalOrders       int64   `json:"total_orders"`
	PendingOrders     int64   `json:"pending_orders"`
	CompletedOrders   int64   `json:"completed_orders"`
	TotalRevenue      float64 `json:"total_revenue"`
	TodayRevenue      float64 `json:"today_revenue"`
	TotalProducts     int64   `json:"total_products"`
	ActiveProducts    int64   `json:"active_products"`
	LowStockProducts  int64   `json:"low_stock_products"`
	TotalCategories   int64   `json:"total_categories"`
	ActiveCategories  int64   `json:"active_categories"`
	RecentOrders      []models.Order `json:"recent_orders"`
	TopProducts       []ProductStats `json:"top_products"`
	RecentUsers       []models.User `json:"recent_users"`
}

// Product statistics for admin
type ProductStats struct {
	ProductID    uint    `json:"product_id"`
	ProductName  string  `json:"product_name"`
	SKU          string  `json:"sku"`
	Price        float64 `json:"price"`
	Stock        int64   `json:"stock"`
	Orders       int64   `json:"orders"`
	Revenue      float64 `json:"revenue"`
	Views        int64   `json:"views"`
	IsActive     bool    `json:"is_active"`
}

// System settings
type SystemSettings struct {
	ID          uint            `json:"id" gorm:"primarykey"`
	Key         string          `json:"key" gorm:"uniqueIndex;not null"`
	Value       string          `json:"value"`
	Type        string          `json:"type"` // string, number, boolean, json
	Description string          `json:"description"`
	IsPublic    bool            `json:"is_public" gorm:"default:false"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// Admin activity log
type AdminActivityLog struct {
	ID          uint      `json:"id" gorm:"primarykey"`
	AdminID     uint      `json:"admin_id" gorm:"not null"`
	Action      string    `json:"action" gorm:"not null"`
	Resource    string    `json:"resource" gorm:"not null"`
	ResourceID  *uint     `json:"resource_id"`
	Details     string    `json:"details"`
	IPAddress   string    `json:"ip_address"`
	UserAgent   string    `json:"user_agent"`
	Timestamp   time.Time `json:"timestamp" gorm:"not null"`
	
	// Relations
	Admin models.User `json:"admin,omitempty" gorm:"foreignKey:AdminID"`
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
		&SystemSettings{},
		&AdminActivityLog{},
		&models.User{},
		&models.Order{},
		&models.Product{},
		&models.Category{},
		&models.Inventory{},
	); err != nil {
		logger.Fatal("Failed to run migrations:", err)
	}
	
	// Create default settings
	createDefaultSettings()
	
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
	
	// Start server
	logger.Printf("Admin service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Admin authentication
	auth := api.Group("/admin/auth")
	auth.Post("/login", adminLogin)
	auth.Post("/logout", adminLogout)
	
	// All admin routes require authentication
	admin := api.Group("/admin")
	admin.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	admin.Use(middleware.AdminMiddleware())
	admin.Use(logAdminActivity)
	
	// Dashboard
	admin.Get("/dashboard", getDashboard)
	
	// User management
	users := admin.Group("/users")
	users.Get("/", getUsers)
	users.Get("/:id", getUser)
	users.Put("/:id", updateUser)
	users.Delete("/:id", deleteUser)
	users.Put("/:id/activate", activateUser)
	users.Put("/:id/deactivate", deactivateUser)
	
	// Product management
	products := admin.Group("/products")
	products.Get("/", getProducts)
	products.Get("/:id", getProduct)
	products.Post("/", createProduct)
	products.Put("/:id", updateProduct)
	products.Delete("/:id", deleteProduct)
	products.Put("/:id/activate", activateProduct)
	products.Put("/:id/deactivate", deactivateProduct)
	products.Get("/stats", getProductStats)
	
	// Category management
	categories := admin.Group("/categories")
	categories.Get("/", getCategories)
	categories.Get("/:id", getCategory)
	categories.Post("/", createCategory)
	categories.Put("/:id", updateCategory)
	categories.Delete("/:id", deleteCategory)
	
	// Order management
	orders := admin.Group("/orders")
	orders.Get("/", getOrders)
	orders.Get("/:id", getOrder)
	orders.Put("/:id/status", updateOrderStatus)
	orders.Put("/:id/payment-status", updatePaymentStatus)
	orders.Put("/:id/shipping-status", updateShippingStatus)
	orders.Get("/stats", getOrderStats)
	
	// Inventory management
	inventory := admin.Group("/inventory")
	inventory.Get("/", getInventory)
	inventory.Put("/:id", updateInventory)
	inventory.Post("/bulk-update", bulkUpdateInventory)
	inventory.Get("/low-stock", getLowStockItems)
	inventory.Get("/reports", getInventoryReports)
	
	// System settings
	settings := admin.Group("/settings")
	settings.Get("/", getSettings)
	settings.Put("/:id", updateSetting)
	settings.Post("/", createSetting)
	settings.Delete("/:id", deleteSetting)
	
	// Activity logs
	admin.Get("/activity-logs", getActivityLogs)
	
	// System info
	admin.Get("/system-info", getSystemInfo)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "admin",
		})
	})
}

func adminLogin(c *fiber.Ctx) error {
	var req struct {
		Email    string `json:"email" validate:"required,email"`
		Password string `json:"password" validate:"required"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Find admin user
	var user models.User
	if err := database.DB.Where("email = ? AND role = ? AND is_active = ?", req.Email, "admin", true).First(&user).Error; err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid credentials",
		})
	}
	
	// Check password (in production, use bcrypt)
	if user.Password != req.Password {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "Invalid credentials",
		})
	}
	
	// Generate JWT token
	token, err := generateAdminJWT(user, cfg.JWTSecret, cfg.JWTExpiration)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to generate token",
		})
	}
	
	// Log admin login
	logAdminActivity(c, "login", "admin", nil, fmt.Sprintf("Admin %s logged in", user.Email))
	
	return c.JSON(fiber.Map{
		"message": "Login successful",
		"user": fiber.Map{
			"id":         user.ID,
			"email":      user.Email,
			"username":   user.Username,
			"first_name": user.FirstName,
			"last_name":  user.LastName,
			"role":       user.Role,
		},
		"token": token,
	})
}

func adminLogout(c *fiber.Ctx) error {
	// Log admin logout
	userID := c.Locals("user_id").(uint)
	logAdminActivity(c, "logout", "admin", &userID, "Admin logged out")
	
	return c.JSON(fiber.Map{
		"message": "Logout successful",
	})
}

func getDashboard(c *fiber.Ctx) error {
	var dashboard AdminDashboard
	
	// User statistics
	database.DB.Model(&models.User{}).Count(&dashboard.TotalUsers)
	database.DB.Model(&models.User{}).Where("is_active = ?", true).Count(&dashboard.ActiveUsers)
	
	today := time.Now().Truncate(24 * time.Hour)
	database.DB.Model(&models.User{}).Where("created_at >= ?", today).Count(&dashboard.NewUsersToday)
	
	// Order statistics
	database.DB.Model(&models.Order{}).Count(&dashboard.TotalOrders)
	database.DB.Model(&models.Order{}).Where("status = ?", "pending").Count(&dashboard.PendingOrders)
	database.DB.Model(&models.Order{}).Where("status IN ?", []string{"completed", "delivered"}).Count(&dashboard.CompletedOrders)
	
	// Revenue statistics
	database.DB.Model(&models.Order{}).Where("status IN ?", []string{"completed", "delivered"}).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&dashboard.TotalRevenue)
	
	database.DB.Model(&models.Order{}).Where("status IN ? AND DATE(created_at) = ?", 
		[]string{"completed", "delivered"}, today.Format("2006-01-02")).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&dashboard.TodayRevenue)
	
	// Product statistics
	database.DB.Model(&models.Product{}).Count(&dashboard.TotalProducts)
	database.DB.Model(&models.Product{}).Where("is_active = ?", true).Count(&dashboard.ActiveProducts)
	
	// Low stock products
	database.DB.Model(&models.Inventory{}).Where("(quantity - reserved_qty) <= 10").Count(&dashboard.LowStockProducts)
	
	// Category statistics
	database.DB.Model(&models.Category{}).Count(&dashboard.TotalCategories)
	database.DB.Model(&models.Category{}).Where("is_active = ?", true).Count(&dashboard.ActiveCategories)
	
	// Recent orders
	database.DB.Preload("User").Preload("Items.Product").
		Order("created_at DESC").Limit(10).Find(&dashboard.RecentOrders)
	
	// Top products
	var topProducts []ProductStats
	database.DB.Raw(`
		SELECT 
			p.id as product_id,
			p.name as product_name,
			p.sku,
			p.price,
			COALESCE(SUM(i.quantity), 0) as stock,
			COALESCE(COUNT(oi.id), 0) as orders,
			COALESCE(SUM(oi.price * oi.quantity), 0) as revenue,
			0 as views,
			p.is_active
		FROM products p
		LEFT JOIN inventory i ON i.product_id = p.id
		LEFT JOIN order_items oi ON oi.product_id = p.id
		LEFT JOIN orders o ON oi.order_id = o.id AND o.status IN ?
		GROUP BY p.id, p.name, p.sku, p.price, p.is_active
		ORDER BY revenue DESC
		LIMIT 10
	`, []string{"completed", "delivered"}).Scan(&topProducts)
	dashboard.TopProducts = topProducts
	
	// Recent users
	database.DB.Order("created_at DESC").Limit(10).Find(&dashboard.RecentUsers)
	
	return c.JSON(fiber.Map{
		"dashboard": dashboard,
	})
}

func getUsers(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	search := c.Query("search")
	role := c.Query("role")
	status := c.Query("status")
	
	offset := (page - 1) * limit
	
	query := database.DB.Model(&models.User{})
	
	if search != "" {
		query = query.Where("username ILIKE ? OR email ILIKE ? OR first_name ILIKE ? OR last_name ILIKE ?",
			"%"+search+"%", "%"+search+"%", "%"+search+"%", "%"+search+"%")
	}
	if role != "" {
		query = query.Where("role = ?", role)
	}
	if status != "" {
		if status == "active" {
			query = query.Where("is_active = ?", true)
		} else if status == "inactive" {
			query = query.Where("is_active = ?", false)
		}
	}
	
	var users []models.User
	var total int64
	
	query.Count(&total)
	
	if err := query.Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&users).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch users",
		})
	}
	
	// Remove passwords
	for i := range users {
		users[i].Password = ""
	}
	
	return c.JSON(fiber.Map{
		"users": users,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getUser(c *fiber.Ctx) error {
	userID := c.Params("id")
	
	var user models.User
	if err := database.DB.Preload("Addresses").Preload("Orders").First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}
	
	// Remove password
	user.Password = ""
	
	return c.JSON(fiber.Map{
		"user": user,
	})
}

func updateUser(c *fiber.Ctx) error {
	userID := c.Params("id")
	
	var req struct {
		Username  string `json:"username"`
		Email     string `json:"email"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Phone     string `json:"phone"`
		Role      string `json:"role"`
		IsActive  bool   `json:"is_active"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}
	
	// Update fields
	if req.Username != "" {
		user.Username = req.Username
	}
	if req.Email != "" {
		user.Email = req.Email
	}
	if req.FirstName != "" {
		user.FirstName = req.FirstName
	}
	if req.LastName != "" {
		user.LastName = req.LastName
	}
	if req.Phone != "" {
		user.Phone = req.Phone
	}
	if req.Role != "" {
		user.Role = req.Role
	}
	user.IsActive = req.IsActive
	
	if err := database.DB.Save(&user).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update user",
		})
	}
	
	// Log activity
	logAdminActivity(c, "update", "user", &user.ID, fmt.Sprintf("Updated user %s", user.Username))
	
	return c.JSON(fiber.Map{
		"message": "User updated successfully",
		"user": user,
	})
}

func deleteUser(c *fiber.Ctx) error {
	userID := c.Params("id")
	
	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}
	
	if err := database.DB.Delete(&user).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete user",
		})
	}
	
	// Log activity
	logAdminActivity(c, "delete", "user", &user.ID, fmt.Sprintf("Deleted user %s", user.Username))
	
	return c.JSON(fiber.Map{
		"message": "User deleted successfully",
	})
}

func activateUser(c *fiber.Ctx) error {
	userID := c.Params("id")
	
	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}
	
	user.IsActive = true
	if err := database.DB.Save(&user).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to activate user",
		})
	}
	
	// Log activity
	logAdminActivity(c, "activate", "user", &user.ID, fmt.Sprintf("Activated user %s", user.Username))
	
	return c.JSON(fiber.Map{
		"message": "User activated successfully",
	})
}

func deactivateUser(c *fiber.Ctx) error {
	userID := c.Params("id")
	
	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}
	
	user.IsActive = false
	if err := database.DB.Save(&user).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to deactivate user",
		})
	}
	
	// Log activity
	logAdminActivity(c, "deactivate", "user", &user.ID, fmt.Sprintf("Deactivated user %s", user.Username))
	
	return c.JSON(fiber.Map{
		"message": "User deactivated successfully",
	})
}

func getProducts(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	search := c.Query("search")
	categoryID := c.Query("category_id")
	status := c.Query("status")
	
	offset := (page - 1) * limit
	
	query := database.DB.Model(&models.Product{})
	
	if search != "" {
		query = query.Where("name ILIKE ? OR description ILIKE ? OR sku ILIKE ?",
			"%"+search+"%", "%"+search+"%", "%"+search+"%")
	}
	if categoryID != "" {
		query = query.Where("category_id = ?", categoryID)
	}
	if status != "" {
		if status == "active" {
			query = query.Where("is_active = ?", true)
		} else if status == "inactive" {
			query = query.Where("is_active = ?", false)
		}
	}
	
	var products []models.Product
	var total int64
	
	query.Count(&total)
	
	if err := query.Preload("Category").Preload("Images").
		Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&products).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch products",
		})
	}
	
	return c.JSON(fiber.Map{
		"products": products,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getProduct(c *fiber.Ctx) error {
	productID := c.Params("id")
	
	var product models.Product
	if err := database.DB.Preload("Category").Preload("Images").Preload("Variants").Preload("Inventory").
		First(&product, productID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"product": product,
	})
}

func createProduct(c *fiber.Ctx) error {
	var req struct {
		Name         string  `json:"name" validate:"required"`
		Slug         string  `json:"slug" validate:"required"`
		Description  string  `json:"description"`
		SKU          string  `json:"sku" validate:"required"`
		Price        float64 `json:"price" validate:"required"`
		ComparePrice *float64 `json:"compare_price"`
		CostPrice    *float64 `json:"cost_price"`
		Weight       float64 `json:"weight"`
		Dimensions   string  `json:"dimensions"`
		CategoryID   uint    `json:"category_id" validate:"required"`
		IsActive     bool    `json:"is_active"`
		IsDigital    bool    `json:"is_digital"`
		Tags         string  `json:"tags"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	product := models.Product{
		Name:         req.Name,
		Slug:         req.Slug,
		Description:  req.Description,
		SKU:          req.SKU,
		Price:        req.Price,
		ComparePrice: req.ComparePrice,
		CostPrice:    req.CostPrice,
		Weight:       req.Weight,
		Dimensions:   req.Dimensions,
		CategoryID:   req.CategoryID,
		IsActive:     req.IsActive,
		IsDigital:    req.IsDigital,
		Tags:         req.Tags,
	}
	
	if err := database.DB.Create(&product).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create product",
		})
	}
	
	// Log activity
	logAdminActivity(c, "create", "product", &product.ID, fmt.Sprintf("Created product %s", product.Name))
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Product created successfully",
		"product": product,
	})
}

func updateProduct(c *fiber.Ctx) error {
	productID := c.Params("id")
	
	var req struct {
		Name         string  `json:"name"`
		Slug         string  `json:"slug"`
		Description  string  `json:"description"`
		SKU          string  `json:"sku"`
		Price        float64 `json:"price"`
		ComparePrice *float64 `json:"compare_price"`
		CostPrice    *float64 `json:"cost_price"`
		Weight       float64 `json:"weight"`
		Dimensions   string  `json:"dimensions"`
		CategoryID   uint    `json:"category_id"`
		IsActive     bool    `json:"is_active"`
		IsDigital    bool    `json:"is_digital"`
		Tags         string  `json:"tags"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var product models.Product
	if err := database.DB.First(&product, productID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}
	
	// Update fields
	if req.Name != "" {
		product.Name = req.Name
	}
	if req.Slug != "" {
		product.Slug = req.Slug
	}
	if req.Description != "" {
		product.Description = req.Description
	}
	if req.SKU != "" {
		product.SKU = req.SKU
	}
	if req.Price != 0 {
		product.Price = req.Price
	}
	product.ComparePrice = req.ComparePrice
	product.CostPrice = req.CostPrice
	product.Weight = req.Weight
	product.Dimensions = req.Dimensions
	if req.CategoryID != 0 {
		product.CategoryID = req.CategoryID
	}
	product.IsActive = req.IsActive
	product.IsDigital = req.IsDigital
	product.Tags = req.Tags
	
	if err := database.DB.Save(&product).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update product",
		})
	}
	
	// Log activity
	logAdminActivity(c, "update", "product", &product.ID, fmt.Sprintf("Updated product %s", product.Name))
	
	return c.JSON(fiber.Map{
		"message": "Product updated successfully",
		"product": product,
	})
}

func deleteProduct(c *fiber.Ctx) error {
	productID := c.Params("id")
	
	var product models.Product
	if err := database.DB.First(&product, productID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}
	
	if err := database.DB.Delete(&product).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete product",
		})
	}
	
	// Log activity
	logAdminActivity(c, "delete", "product", &product.ID, fmt.Sprintf("Deleted product %s", product.Name))
	
	return c.JSON(fiber.Map{
		"message": "Product deleted successfully",
	})
}

func activateProduct(c *fiber.Ctx) error {
	productID := c.Params("id")
	
	var product models.Product
	if err := database.DB.First(&product, productID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}
	
	product.IsActive = true
	if err := database.DB.Save(&product).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to activate product",
		})
	}
	
	// Log activity
	logAdminActivity(c, "activate", "product", &product.ID, fmt.Sprintf("Activated product %s", product.Name))
	
	return c.JSON(fiber.Map{
		"message": "Product activated successfully",
	})
}

func deactivateProduct(c *fiber.Ctx) error {
	productID := c.Params("id")
	
	var product models.Product
	if err := database.DB.First(&product, productID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}
	
	product.IsActive = false
	if err := database.DB.Save(&product).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to deactivate product",
		})
	}
	
	// Log activity
	logAdminActivity(c, "deactivate", "product", &product.ID, fmt.Sprintf("Deactivated product %s", product.Name))
	
	return c.JSON(fiber.Map{
		"message": "Product deactivated successfully",
	})
}

func getProductStats(c *fiber.Ctx) error {
	var stats struct {
		TotalProducts     int64 `json:"total_products"`
		ActiveProducts    int64 `json:"active_products"`
		InactiveProducts  int64 `json:"inactive_products"`
		DigitalProducts   int64 `json:"digital_products"`
		PhysicalProducts  int64 `json:"physical_products"`
		LowStockProducts  int64 `json:"low_stock_products"`
		OutOfStockProducts int64 `json:"out_of_stock_products"`
		TopSellingProducts []ProductStats `json:"top_selling_products"`
	}
	
	database.DB.Model(&models.Product{}).Count(&stats.TotalProducts)
	database.DB.Model(&models.Product{}).Where("is_active = ?", true).Count(&stats.ActiveProducts)
	database.DB.Model(&models.Product{}).Where("is_active = ?", false).Count(&stats.InactiveProducts)
	database.DB.Model(&models.Product{}).Where("is_digital = ?", true).Count(&stats.DigitalProducts)
	database.DB.Model(&models.Product{}).Where("is_digital = ?", false).Count(&stats.PhysicalProducts)
	
	// Low stock and out of stock
	database.DB.Model(&models.Inventory{}).Where("(quantity - reserved_qty) <= 10").Count(&stats.LowStockProducts)
	database.DB.Model(&models.Inventory{}).Where("(quantity - reserved_qty) <= 0").Count(&stats.OutOfStockProducts)
	
	// Top selling products
	database.DB.Raw(`
		SELECT 
			p.id as product_id,
			p.name as product_name,
			p.sku,
			p.price,
			COALESCE(SUM(i.quantity), 0) as stock,
			COALESCE(COUNT(oi.id), 0) as orders,
			COALESCE(SUM(oi.price * oi.quantity), 0) as revenue,
			0 as views,
			p.is_active
		FROM products p
		LEFT JOIN inventory i ON i.product_id = p.id
		LEFT JOIN order_items oi ON oi.product_id = p.id
		LEFT JOIN orders o ON oi.order_id = o.id AND o.status IN ?
		GROUP BY p.id, p.name, p.sku, p.price, p.is_active
		ORDER BY orders DESC
		LIMIT 10
	`, []string{"completed", "delivered"}).Scan(&stats.TopSellingProducts)
	
	return c.JSON(fiber.Map{
		"product_stats": stats,
	})
}

// Additional functions for categories, orders, inventory, settings, etc.
// (Implementation similar to products and users)

func getCategories(c *fiber.Ctx) error {
	var categories []models.Category
	if err := database.DB.Preload("Children").Find(&categories).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch categories",
		})
	}
	
	return c.JSON(fiber.Map{
		"categories": categories,
	})
}

func getCategory(c *fiber.Ctx) error {
	categoryID := c.Params("id")
	
	var category models.Category
	if err := database.DB.Preload("Children").Preload("Products").First(&category, categoryID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Category not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"category": category,
	})
}

func createCategory(c *fiber.Ctx) error {
	var req struct {
		Name        string `json:"name" validate:"required"`
		Slug        string `json:"slug" validate:"required"`
		Description string `json:"description"`
		ImageURL    string `json:"image_url"`
		ParentID    *uint  `json:"parent_id"`
		IsActive    bool   `json:"is_active"`
		SortOrder   int    `json:"sort_order"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	category := models.Category{
		Name:        req.Name,
		Slug:        req.Slug,
		Description: req.Description,
		ImageURL:    req.ImageURL,
		ParentID:    req.ParentID,
		IsActive:    req.IsActive,
		SortOrder:   req.SortOrder,
	}
	
	if err := database.DB.Create(&category).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create category",
		})
	}
	
	// Log activity
	logAdminActivity(c, "create", "category", &category.ID, fmt.Sprintf("Created category %s", category.Name))
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Category created successfully",
		"category": category,
	})
}

func updateCategory(c *fiber.Ctx) error {
	categoryID := c.Params("id")
	
	var req struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Description string `json:"description"`
		ImageURL    string `json:"image_url"`
		ParentID    *uint  `json:"parent_id"`
		IsActive    bool   `json:"is_active"`
		SortOrder   int    `json:"sort_order"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var category models.Category
	if err := database.DB.First(&category, categoryID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Category not found",
		})
	}
	
	// Update fields
	if req.Name != "" {
		category.Name = req.Name
	}
	if req.Slug != "" {
		category.Slug = req.Slug
	}
	if req.Description != "" {
		category.Description = req.Description
	}
	if req.ImageURL != "" {
		category.ImageURL = req.ImageURL
	}
	category.ParentID = req.ParentID
	category.IsActive = req.IsActive
	category.SortOrder = req.SortOrder
	
	if err := database.DB.Save(&category).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update category",
		})
	}
	
	// Log activity
	logAdminActivity(c, "update", "category", &category.ID, fmt.Sprintf("Updated category %s", category.Name))
	
	return c.JSON(fiber.Map{
		"message": "Category updated successfully",
		"category": category,
	})
}

func deleteCategory(c *fiber.Ctx) error {
	categoryID := c.Params("id")
	
	var category models.Category
	if err := database.DB.First(&category, categoryID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Category not found",
		})
	}
	
	if err := database.DB.Delete(&category).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete category",
		})
	}
	
	// Log activity
	logAdminActivity(c, "delete", "category", &category.ID, fmt.Sprintf("Deleted category %s", category.Name))
	
	return c.JSON(fiber.Map{
		"message": "Category deleted successfully",
	})
}

func getOrders(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	status := c.Query("status")
	userID := c.Query("user_id")
	
	offset := (page - 1) * limit
	
	query := database.DB.Model(&models.Order{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	
	var orders []models.Order
	var total int64
	
	query.Count(&total)
	
	if err := query.Preload("User").Preload("Items.Product").
		Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&orders).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch orders",
		})
	}
	
	return c.JSON(fiber.Map{
		"orders": orders,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getOrder(c *fiber.Ctx) error {
	orderID := c.Params("id")
	
	var order models.Order
	if err := database.DB.Preload("User").Preload("Items.Product").Preload("Items.Variant").
		First(&order, orderID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"order": order,
	})
}

func updateOrderStatus(c *fiber.Ctx) error {
	orderID := c.Params("id")
	
	var req struct {
		Status         string `json:"status" validate:"required"`
		TrackingNumber string `json:"tracking_number"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var order models.Order
	if err := database.DB.First(&order, orderID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found",
		})
	}
	
	order.Status = req.Status
	if req.TrackingNumber != "" {
		order.TrackingNumber = req.TrackingNumber
	}
	
	if err := database.DB.Save(&order).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update order",
		})
	}
	
	// Log activity
	logAdminActivity(c, "update", "order", &order.ID, fmt.Sprintf("Updated order %s status to %s", order.OrderNumber, req.Status))
	
	return c.JSON(fiber.Map{
		"message": "Order status updated successfully",
		"order": order,
	})
}

func updatePaymentStatus(c *fiber.Ctx) error {
	orderID := c.Params("id")
	
	var req struct {
		PaymentStatus string `json:"payment_status" validate:"required"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var order models.Order
	if err := database.DB.First(&order, orderID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found",
		})
	}
	
	order.PaymentStatus = req.PaymentStatus
	
	if err := database.DB.Save(&order).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update payment status",
		})
	}
	
	// Log activity
	logAdminActivity(c, "update", "order", &order.ID, fmt.Sprintf("Updated order %s payment status to %s", order.OrderNumber, req.PaymentStatus))
	
	return c.JSON(fiber.Map{
		"message": "Payment status updated successfully",
		"order": order,
	})
}

func updateShippingStatus(c *fiber.Ctx) error {
	orderID := c.Params("id")
	
	var req struct {
		ShippingStatus string `json:"shipping_status" validate:"required"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var order models.Order
	if err := database.DB.First(&order, orderID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found",
		})
	}
	
	order.ShippingStatus = req.ShippingStatus
	
	if err := database.DB.Save(&order).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update shipping status",
		})
	}
	
	// Log activity
	logAdminActivity(c, "update", "order", &order.ID, fmt.Sprintf("Updated order %s shipping status to %s", order.OrderNumber, req.ShippingStatus))
	
	return c.JSON(fiber.Map{
		"message": "Shipping status updated successfully",
		"order": order,
	})
}

func getOrderStats(c *fiber.Ctx) error {
	var stats struct {
		TotalOrders     int64   `json:"total_orders"`
		PendingOrders   int64   `json:"pending_orders"`
		CompletedOrders int64   `json:"completed_orders"`
		CancelledOrders int64   `json:"cancelled_orders"`
		TotalRevenue    float64 `json:"total_revenue"`
		TodayRevenue    float64 `json:"today_revenue"`
		AverageOrderValue float64 `json:"average_order_value"`
	}
	
	// Count orders by status
	database.DB.Model(&models.Order{}).Count(&stats.TotalOrders)
	database.DB.Model(&models.Order{}).Where("status = ?", "pending").Count(&stats.PendingOrders)
	database.DB.Model(&models.Order{}).Where("status = ?", "completed").Count(&stats.CompletedOrders)
	database.DB.Model(&models.Order{}).Where("status = ?", "cancelled").Count(&stats.CancelledOrders)
	
	// Calculate revenue
	database.DB.Model(&models.Order{}).Where("status IN ?", []string{"completed", "shipped", "delivered"}).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&stats.TotalRevenue)
	
	// Today's revenue
	today := time.Now().Format("2006-01-02")
	database.DB.Model(&models.Order{}).Where("status IN ? AND DATE(created_at) = ?", 
		[]string{"completed", "shipped", "delivered"}, today).
		Select("COALESCE(SUM(total_amount), 0)").Scan(&stats.TodayRevenue)
	
	// Average order value
	database.DB.Model(&models.Order{}).Where("status IN ?", []string{"completed", "shipped", "delivered"}).
		Select("COALESCE(AVG(total_amount), 0)").Scan(&stats.AverageOrderValue)
	
	return c.JSON(fiber.Map{
		"order_stats": stats,
	})
}

func getInventory(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	productID := c.Query("product_id")
	warehouseID := c.Query("warehouse_id")
	
	offset := (page - 1) * limit
	
	query := database.DB.Model(&models.Inventory{})
	
	if productID != "" {
		query = query.Where("product_id = ?", productID)
	}
	if warehouseID != "" {
		query = query.Where("warehouse_id = ?", warehouseID)
	}
	
	var inventories []models.Inventory
	var total int64
	
	query.Count(&total)
	
	if err := query.Preload("Product").Preload("Variant").Preload("Warehouse").
		Offset(offset).Limit(limit).Find(&inventories).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch inventory",
		})
	}
	
	return c.JSON(fiber.Map{
		"inventory": inventories,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func updateInventory(c *fiber.Ctx) error {
	inventoryID := c.Params("id")
	
	var req struct {
		Quantity    int    `json:"quantity" validate:"required"`
		ReservedQty int    `json:"reserved_qty"`
		Location    string `json:"location"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var inventory models.Inventory
	if err := database.DB.First(&inventory, inventoryID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Inventory not found",
		})
	}
	
	inventory.Quantity = req.Quantity
	inventory.ReservedQty = req.ReservedQty
	inventory.Location = req.Location
	
	if err := database.DB.Save(&inventory).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update inventory",
		})
	}
	
	// Log activity
	logAdminActivity(c, "update", "inventory", &inventory.ID, fmt.Sprintf("Updated inventory for product %d", inventory.ProductID))
	
	return c.JSON(fiber.Map{
		"message": "Inventory updated successfully",
		"inventory": inventory,
	})
}

func bulkUpdateInventory(c *fiber.Ctx) error {
	var req struct {
		Updates []struct {
			ProductID   uint `json:"product_id" validate:"required"`
			VariantID   *uint `json:"variant_id"`
			WarehouseID uint `json:"warehouse_id" validate:"required"`
			Quantity    int  `json:"quantity" validate:"required"`
			ReservedQty int  `json:"reserved_qty"`
			Location    string `json:"location"`
		} `json:"updates" validate:"required"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var results []fiber.Map
	
	for _, update := range req.Updates {
		var inventory models.Inventory
		query := database.DB.Where("product_id = ? AND warehouse_id = ?", update.ProductID, update.WarehouseID)
		if update.VariantID != nil {
			query = query.Where("variant_id = ?", *update.VariantID)
		} else {
			query = query.Where("variant_id IS NULL")
		}
		
		if err := query.First(&inventory).Error; err != nil {
			// Create new inventory record
			inventory = models.Inventory{
				ProductID:   update.ProductID,
				VariantID:   update.VariantID,
				WarehouseID: update.WarehouseID,
				Quantity:    update.Quantity,
				ReservedQty: update.ReservedQty,
				Location:    update.Location,
			}
			database.DB.Create(&inventory)
		} else {
			// Update existing inventory record
			inventory.Quantity = update.Quantity
			inventory.ReservedQty = update.ReservedQty
			inventory.Location = update.Location
			database.DB.Save(&inventory)
		}
		
		results = append(results, fiber.Map{
			"product_id": update.ProductID,
			"warehouse_id": update.WarehouseID,
			"quantity": inventory.Quantity,
			"reserved_qty": inventory.ReservedQty,
			"location": inventory.Location,
		})
	}
	
	// Log activity
	logAdminActivity(c, "bulk_update", "inventory", nil, fmt.Sprintf("Bulk updated %d inventory records", len(req.Updates)))
	
	return c.JSON(fiber.Map{
		"message": "Bulk inventory update completed successfully",
		"results": results,
	})
}

func getLowStockItems(c *fiber.Ctx) error {
	threshold, _ := strconv.Atoi(c.Query("threshold", "10"))
	
	var inventories []models.Inventory
	if err := database.DB.Where("(quantity - reserved_qty) <= ?", threshold).
		Preload("Product").Preload("Variant").Preload("Warehouse").
		Find(&inventories).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch low stock items",
		})
	}
	
	return c.JSON(fiber.Map{
		"low_stock_items": inventories,
		"threshold": threshold,
	})
}

func getInventoryReports(c *fiber.Ctx) error {
	reportType := c.Query("type", "summary")
	
	switch reportType {
	case "summary":
		return getInventorySummaryReport(c)
	case "movements":
		return getInventoryMovementsReport(c)
	case "low_stock":
		return getLowStockReport(c)
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid report type",
		})
	}
}

func getInventorySummaryReport(c *fiber.Ctx) error {
	var report struct {
		WarehouseSummaries []struct {
			WarehouseID   uint    `json:"warehouse_id"`
			WarehouseName string  `json:"warehouse_name"`
			TotalItems    int64   `json:"total_items"`
			TotalValue    float64 `json:"total_value"`
		} `json:"warehouse_summaries"`
		ProductSummaries []struct {
			ProductID   uint    `json:"product_id"`
			ProductName string  `json:"product_name"`
			TotalStock  int64   `json:"total_stock"`
			TotalValue  float64 `json:"total_value"`
		} `json:"product_summaries"`
	}
	
	// Get warehouse summaries
	database.DB.Table("inventory").
		Select("inventory.warehouse_id, warehouses.name as warehouse_name, COUNT(*) as total_items, COALESCE(SUM(inventory.quantity * products.price), 0) as total_value").
		Joins("JOIN warehouses ON inventory.warehouse_id = warehouses.id").
		Joins("JOIN products ON inventory.product_id = products.id").
		Group("inventory.warehouse_id, warehouses.name").
		Scan(&report.WarehouseSummaries)
	
	// Get product summaries
	database.DB.Table("inventory").
		Select("inventory.product_id, products.name as product_name, SUM(inventory.quantity) as total_stock, COALESCE(SUM(inventory.quantity * products.price), 0) as total_value").
		Joins("JOIN products ON inventory.product_id = products.id").
		Group("inventory.product_id, products.name").
		Scan(&report.ProductSummaries)
	
	return c.JSON(fiber.Map{
		"inventory_report": report,
	})
}

func getInventoryMovementsReport(c *fiber.Ctx) error {
	startDate := c.Query("start_date")
	endDate := c.Query("end_date")
	
	query := database.DB.Model(&models.InventoryMovement{}).
		Preload("Product").Preload("Variant").Preload("Warehouse")
	
	if startDate != "" {
		query = query.Where("created_at >= ?", startDate)
	}
	if endDate != "" {
		query = query.Where("created_at <= ?", endDate)
	}
	
	var movements []models.InventoryMovement
	if err := query.Order("created_at DESC").Find(&movements).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch movements report",
		})
	}
	
	return c.JSON(fiber.Map{
		"movements_report": movements,
	})
}

func getLowStockReport(c *fiber.Ctx) error {
	threshold, _ := strconv.Atoi(c.Query("threshold", "10"))
	
	var report []struct {
		ProductID     uint   `json:"product_id"`
		ProductName   string `json:"product_name"`
		VariantID     *uint  `json:"variant_id"`
		VariantName   string `json:"variant_name"`
		WarehouseID   uint   `json:"warehouse_id"`
		WarehouseName string `json:"warehouse_name"`
		CurrentStock  int    `json:"current_stock"`
		ReservedQty   int    `json:"reserved_qty"`
		AvailableQty  int    `json:"available_qty"`
	}
	
	database.DB.Table("inventory").
		Select("inventory.product_id, products.name as product_name, inventory.variant_id, product_variants.name as variant_name, inventory.warehouse_id, warehouses.name as warehouse_name, inventory.quantity as current_stock, inventory.reserved_qty, (inventory.quantity - inventory.reserved_qty) as available_qty").
		Joins("JOIN products ON inventory.product_id = products.id").
		Joins("LEFT JOIN product_variants ON inventory.variant_id = product_variants.id").
		Joins("JOIN warehouses ON inventory.warehouse_id = warehouses.id").
		Where("(inventory.quantity - inventory.reserved_qty) <= ?", threshold).
		Scan(&report)
	
	return c.JSON(fiber.Map{
		"low_stock_report": report,
		"threshold": threshold,
	})
}

func getSettings(c *fiber.Ctx) error {
	var settings []SystemSettings
	if err := database.DB.Find(&settings).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch settings",
		})
	}
	
	return c.JSON(fiber.Map{
		"settings": settings,
	})
}

func updateSetting(c *fiber.Ctx) error {
	settingID := c.Params("id")
	
	var req struct {
		Value string `json:"value" validate:"required"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var setting SystemSettings
	if err := database.DB.First(&setting, settingID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Setting not found",
		})
	}
	
	setting.Value = req.Value
	
	if err := database.DB.Save(&setting).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update setting",
		})
	}
	
	// Log activity
	logAdminActivity(c, "update", "setting", &setting.ID, fmt.Sprintf("Updated setting %s", setting.Key))
	
	return c.JSON(fiber.Map{
		"message": "Setting updated successfully",
		"setting": setting,
	})
}

func createSetting(c *fiber.Ctx) error {
	var req struct {
		Key         string `json:"key" validate:"required"`
		Value       string `json:"value" validate:"required"`
		Type        string `json:"type" validate:"required"`
		Description string `json:"description"`
		IsPublic    bool   `json:"is_public"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	setting := SystemSettings{
		Key:         req.Key,
		Value:       req.Value,
		Type:        req.Type,
		Description: req.Description,
		IsPublic:    req.IsPublic,
	}
	
	if err := database.DB.Create(&setting).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create setting",
		})
	}
	
	// Log activity
	logAdminActivity(c, "create", "setting", &setting.ID, fmt.Sprintf("Created setting %s", setting.Key))
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Setting created successfully",
		"setting": setting,
	})
}

func deleteSetting(c *fiber.Ctx) error {
	settingID := c.Params("id")
	
	var setting SystemSettings
	if err := database.DB.First(&setting, settingID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Setting not found",
		})
	}
	
	if err := database.DB.Delete(&setting).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete setting",
		})
	}
	
	// Log activity
	logAdminActivity(c, "delete", "setting", &setting.ID, fmt.Sprintf("Deleted setting %s", setting.Key))
	
	return c.JSON(fiber.Map{
		"message": "Setting deleted successfully",
	})
}

func getActivityLogs(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	action := c.Query("action")
	resource := c.Query("resource")
	
	offset := (page - 1) * limit
	
	query := database.DB.Model(&AdminActivityLog{})
	if action != "" {
		query = query.Where("action = ?", action)
	}
	if resource != "" {
		query = query.Where("resource = ?", resource)
	}
	
	var logs []AdminActivityLog
	var total int64
	
	query.Count(&total)
	
	if err := query.Preload("Admin").
		Order("timestamp DESC").
		Offset(offset).Limit(limit).Find(&logs).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch activity logs",
		})
	}
	
	return c.JSON(fiber.Map{
		"activity_logs": logs,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getSystemInfo(c *fiber.Ctx) error {
	var info struct {
		DatabaseVersion string `json:"database_version"`
		GoVersion       string `json:"go_version"`
		Uptime          string `json:"uptime"`
		MemoryUsage     string `json:"memory_usage"`
		CPUUsage        string `json:"cpu_usage"`
		DiskUsage       string `json:"disk_usage"`
	}
	
	// Get database version
	database.DB.Raw("SELECT version()").Scan(&info.DatabaseVersion)
	
	// Get Go version
	info.GoVersion = "1.21"
	
	// Get uptime (simplified)
	info.Uptime = "24h 30m 15s"
	
	// Get memory usage (simplified)
	info.MemoryUsage = "512MB / 2GB"
	
	// Get CPU usage (simplified)
	info.CPUUsage = "15%"
	
	// Get disk usage (simplified)
	info.DiskUsage = "45GB / 100GB"
	
	return c.JSON(fiber.Map{
		"system_info": info,
	})
}

// Helper functions
func generateAdminJWT(user models.User, secret string, expiration int) (string, error) {
	// TODO: Implement JWT generation for admin
	return "admin-jwt-token", nil
}

func logAdminActivity(c *fiber.Ctx, action, resource string, resourceID *uint, details string) {
	userID := c.Locals("user_id").(uint)
	
	activity := AdminActivityLog{
		AdminID:    userID,
		Action:     action,
		Resource:   resource,
		ResourceID: resourceID,
		Details:    details,
		IPAddress:  c.IP(),
		UserAgent:  c.Get("User-Agent"),
		Timestamp:  time.Now(),
	}
	
	database.DB.Create(&activity)
}

func createDefaultSettings() {
	settings := []SystemSettings{
		{
			Key:         "site_name",
			Value:       "TGMarket",
			Type:        "string",
			Description: "Site name",
			IsPublic:    true,
		},
		{
			Key:         "site_description",
			Value:       "Modern e-commerce platform",
			Type:        "string",
			Description: "Site description",
			IsPublic:    true,
		},
		{
			Key:         "currency",
			Value:       "USD",
			Type:        "string",
			Description: "Default currency",
			IsPublic:    true,
		},
		{
			Key:         "tax_rate",
			Value:       "0.1",
			Type:        "number",
			Description: "Default tax rate",
			IsPublic:    false,
		},
		{
			Key:         "free_shipping_threshold",
			Value:       "100",
			Type:        "number",
			Description: "Free shipping threshold",
			IsPublic:    true,
		},
		{
			Key:         "low_stock_threshold",
			Value:       "10",
			Type:        "number",
			Description: "Low stock threshold",
			IsPublic:    false,
		},
		{
			Key:         "maintenance_mode",
			Value:       "false",
			Type:        "boolean",
			Description: "Maintenance mode",
			IsPublic:    true,
		},
	}
	
	for _, setting := range settings {
		var existing SystemSettings
		if err := database.DB.Where("key = ?", setting.Key).First(&existing).Error; err != nil {
			database.DB.Create(&setting)
		}
	}
}

