package main

import (
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/google/uuid"

	"tgmarket/shared/config"
	"tgmarket/shared/database"
	"tgmarket/shared/logger"
	"tgmarket/shared/middleware"
	"tgmarket/shared/models"
)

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
		&models.Order{},
		&models.OrderItem{},
		&models.Cart{},
		&models.CartItem{},
		&models.Product{},
		&models.ProductVariant{},
		&models.Inventory{},
		&models.User{},
		&models.Address{},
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
	
	// Start server
	logger.Printf("Order service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Protected routes
	api.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	
	// Order routes
	orders := api.Group("/orders")
	orders.Get("/", getOrders)
	orders.Post("/", createOrder)
	orders.Get("/:id", getOrder)
	orders.Put("/:id/cancel", cancelOrder)
	orders.Put("/:id/status", updateOrderStatus)
	
	// Admin routes
	admin := api.Group("/admin")
	admin.Use(middleware.AdminMiddleware())
	admin.Get("/orders", getAllOrders)
	admin.Put("/orders/:id/status", adminUpdateOrderStatus)
	admin.Get("/orders/stats", getOrderStats)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "order",
		})
	})
}

func getOrders(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	status := c.Query("status")
	
	offset := (page - 1) * limit
	
	query := database.DB.Where("user_id = ?", userID)
	if status != "" {
		query = query.Where("status = ?", status)
	}
	
	var orders []models.Order
	var total int64
	
	query.Model(&models.Order{}).Count(&total)
	
	if err := query.Preload("Items.Product").Preload("Items.Variant").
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

func createOrder(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var req struct {
		ShippingAddressID uint   `json:"shipping_address_id" validate:"required"`
		PaymentMethod    string `json:"payment_method" validate:"required"`
		ShippingMethod   string `json:"shipping_method" validate:"required"`
		Notes            string `json:"notes"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Get user's cart
	var cart models.Cart
	if err := database.DB.Where("user_id = ?", userID).
		Preload("Items.Product").Preload("Items.Variant").First(&cart).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Cart not found",
		})
	}
	
	if len(cart.Items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cart is empty",
		})
	}
	
	// Get shipping address
	var address models.Address
	if err := database.DB.Where("id = ? AND user_id = ?", req.ShippingAddressID, userID).First(&address).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Shipping address not found",
		})
	}
	
	// Calculate totals
	var subtotal float64
	var orderItems []models.OrderItem
	
	for _, cartItem := range cart.Items {
		subtotal += cartItem.Price * float64(cartItem.Quantity)
		
		orderItem := models.OrderItem{
			ProductID: cartItem.ProductID,
			VariantID: cartItem.VariantID,
			Quantity:  cartItem.Quantity,
			Price:     cartItem.Price,
		}
		orderItems = append(orderItems, orderItem)
	}
	
	// Calculate shipping cost (simplified)
	shippingCost := calculateShippingCost(req.ShippingMethod, subtotal)
	
	// Calculate tax (simplified - 10%)
	taxAmount := subtotal * 0.1
	
	totalAmount := subtotal + shippingCost + taxAmount
	
	// Generate order number
	orderNumber := generateOrderNumber()
	
	// Create order
	order := models.Order{
		UserID:           userID,
		OrderNumber:      orderNumber,
		Status:           "pending",
		PaymentStatus:    "pending",
		ShippingStatus:   "pending",
		Subtotal:         subtotal,
		TaxAmount:        taxAmount,
		ShippingCost:     shippingCost,
		TotalAmount:      totalAmount,
		CustomerEmail:    "", // Will be filled from user data
		CustomerPhone:    "", // Will be filled from user data
		ShippingAddress:  formatAddress(address),
		PaymentMethod:    req.PaymentMethod,
		ShippingMethod:   req.ShippingMethod,
	}
	
	// Start transaction
	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	
	// Create order
	if err := tx.Create(&order).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create order",
		})
	}
	
	// Create order items
	for i := range orderItems {
		orderItems[i].OrderID = order.ID
		if err := tx.Create(&orderItems[i]).Error; err != nil {
			tx.Rollback()
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to create order items",
			})
		}
	}
	
	// Reserve inventory
	for _, item := range orderItems {
		if err := reserveInventory(tx, item.ProductID, item.VariantID, item.Quantity); err != nil {
			tx.Rollback()
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": fmt.Sprintf("Insufficient inventory for product %d", item.ProductID),
			})
		}
	}
	
	// Clear cart
	if err := tx.Where("cart_id = ?", cart.ID).Delete(&models.CartItem{}).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to clear cart",
		})
	}
	
	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to commit transaction",
		})
	}
	
	// TODO: Send notification to user
	// TODO: Send notification to admin
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Order created successfully",
		"order": fiber.Map{
			"id":            order.ID,
			"order_number":  order.OrderNumber,
			"status":        order.Status,
			"total_amount":  order.TotalAmount,
			"payment_method": order.PaymentMethod,
			"created_at":    order.CreatedAt,
		},
	})
}

func getOrder(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	orderID := c.Params("id")
	
	var order models.Order
	if err := database.DB.Where("id = ? AND user_id = ?", orderID, userID).
		Preload("Items.Product").Preload("Items.Variant").
		First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"order": order,
	})
}

func cancelOrder(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	orderID := c.Params("id")
	
	var order models.Order
	if err := database.DB.Where("id = ? AND user_id = ?", orderID, userID).First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found",
		})
	}
	
	if order.Status == "cancelled" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Order is already cancelled",
		})
	}
	
	if order.Status == "shipped" || order.Status == "delivered" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot cancel shipped or delivered order",
		})
	}
	
	// Start transaction
	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	
	// Update order status
	order.Status = "cancelled"
	if err := tx.Save(&order).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to cancel order",
		})
	}
	
	// Release reserved inventory
	var orderItems []models.OrderItem
	if err := tx.Where("order_id = ?", order.ID).Find(&orderItems).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch order items",
		})
	}
	
	for _, item := range orderItems {
		if err := releaseInventory(tx, item.ProductID, item.VariantID, item.Quantity); err != nil {
			tx.Rollback()
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to release inventory",
			})
		}
	}
	
	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to commit transaction",
		})
	}
	
	// TODO: Send cancellation notification
	
	return c.JSON(fiber.Map{
		"message": "Order cancelled successfully",
	})
}

func updateOrderStatus(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	orderID := c.Params("id")
	
	var req struct {
		Status string `json:"status" validate:"required"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var order models.Order
	if err := database.DB.Where("id = ? AND user_id = ?", orderID, userID).First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found",
		})
	}
	
	// Validate status transition
	if !isValidStatusTransition(order.Status, req.Status) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid status transition",
		})
	}
	
	order.Status = req.Status
	if err := database.DB.Save(&order).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update order status",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Order status updated successfully",
		"order": fiber.Map{
			"id":     order.ID,
			"status": order.Status,
		},
	})
}

func getAllOrders(c *fiber.Ctx) error {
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
	
	if err := query.Preload("Items.Product").Preload("Items.Variant").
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

func adminUpdateOrderStatus(c *fiber.Ctx) error {
	orderID := c.Params("id")
	
	var req struct {
		Status         string `json:"status"`
		PaymentStatus  string `json:"payment_status"`
		ShippingStatus string `json:"shipping_status"`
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
	
	// Update fields
	if req.Status != "" {
		order.Status = req.Status
	}
	if req.PaymentStatus != "" {
		order.PaymentStatus = req.PaymentStatus
	}
	if req.ShippingStatus != "" {
		order.ShippingStatus = req.ShippingStatus
	}
	if req.TrackingNumber != "" {
		order.TrackingNumber = req.TrackingNumber
	}
	
	if err := database.DB.Save(&order).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update order",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Order updated successfully",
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
	
	return c.JSON(fiber.Map{
		"stats": stats,
	})
}

// Helper functions

func generateOrderNumber() string {
	return "ORD-" + uuid.New().String()[:8].ToUpper()
}

func calculateShippingCost(method string, subtotal float64) float64 {
	switch method {
	case "express":
		return 25.0
	case "standard":
		return 10.0
	case "free":
		if subtotal >= 100 {
			return 0.0
		}
		return 5.0
	default:
		return 10.0
	}
}

func formatAddress(address models.Address) string {
	return fmt.Sprintf("%s, %s %s, %s %s, %s",
		address.Street, address.HouseNumber, address.Apartment,
		address.City, address.PostalCode, address.Country)
}

func isValidStatusTransition(current, new string) bool {
	validTransitions := map[string][]string{
		"pending":   {"processing", "cancelled"},
		"processing": {"shipped", "cancelled"},
		"shipped":   {"delivered"},
		"delivered": {"completed"},
		"cancelled": {},
		"completed": {},
	}
	
	for _, validStatus := range validTransitions[current] {
		if validStatus == new {
			return true
		}
	}
	return false
}

func reserveInventory(tx *gorm.DB, productID uint, variantID *uint, quantity int) error {
	var inventory models.Inventory
	query := tx.Where("product_id = ?", productID)
	if variantID != nil {
		query = query.Where("variant_id = ?", *variantID)
	} else {
		query = query.Where("variant_id IS NULL")
	}
	
	if err := query.First(&inventory).Error; err != nil {
		return err
	}
	
	if inventory.Quantity-inventory.ReservedQty < quantity {
		return fmt.Errorf("insufficient inventory")
	}
	
	inventory.ReservedQty += quantity
	return tx.Save(&inventory).Error
}

func releaseInventory(tx *gorm.DB, productID uint, variantID *uint, quantity int) error {
	var inventory models.Inventory
	query := tx.Where("product_id = ?", productID)
	if variantID != nil {
		query = query.Where("variant_id = ?", *variantID)
	} else {
		query = query.Where("variant_id IS NULL")
	}
	
	if err := query.First(&inventory).Error; err != nil {
		return err
	}
	
	inventory.ReservedQty -= quantity
	if inventory.ReservedQty < 0 {
		inventory.ReservedQty = 0
	}
	
	return tx.Save(&inventory).Error
}

