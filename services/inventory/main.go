package main

import (
	"fmt"
	"log"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/recover"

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
		&models.Warehouse{},
		&models.Inventory{},
		&models.Product{},
		&models.ProductVariant{},
		&models.InventoryMovement{},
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
	logger.Printf("Inventory service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Public routes (for product availability)
	api.Get("/inventory/check", checkInventory)
	api.Get("/inventory/product/:id", getProductInventory)
	
	// Protected routes
	api.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	
	// Inventory routes
	inventory := api.Group("/inventory")
	inventory.Get("/", getInventory)
	inventory.Get("/low-stock", getLowStockItems)
	inventory.Get("/movements", getInventoryMovements)
	inventory.Post("/adjust", adjustInventory)
	inventory.Post("/transfer", transferInventory)
	
	// Warehouse routes
	warehouses := api.Group("/warehouses")
	warehouses.Get("/", getWarehouses)
	warehouses.Post("/", createWarehouse)
	warehouses.Get("/:id", getWarehouse)
	warehouses.Put("/:id", updateWarehouse)
	warehouses.Delete("/:id", deleteWarehouse)
	
	// Admin routes
	admin := api.Group("/admin")
	admin.Use(middleware.AdminMiddleware())
	admin.Get("/inventory/stats", getInventoryStats)
	admin.Post("/inventory/bulk-update", bulkUpdateInventory)
	admin.Get("/inventory/reports", getInventoryReports)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "inventory",
		})
	})
}

func checkInventory(c *fiber.Ctx) error {
	productID := c.Query("product_id")
	variantID := c.Query("variant_id")
	warehouseID := c.Query("warehouse_id")
	quantity := c.Query("quantity")
	
	if productID == "" || quantity == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "product_id and quantity are required",
		})
	}
	
	productIDUint, err := strconv.ParseUint(productID, 10, 32)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid product_id",
		})
	}
	
	quantityInt, err := strconv.Atoi(quantity)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid quantity",
		})
	}
	
	query := database.DB.Where("product_id = ?", productIDUint)
	
	if variantID != "" {
		variantIDUint, err := strconv.ParseUint(variantID, 10, 32)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid variant_id",
			})
		}
		query = query.Where("variant_id = ?", variantIDUint)
	} else {
		query = query.Where("variant_id IS NULL")
	}
	
	if warehouseID != "" {
		warehouseIDUint, err := strconv.ParseUint(warehouseID, 10, 32)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Invalid warehouse_id",
			})
		}
		query = query.Where("warehouse_id = ?", warehouseIDUint)
	}
	
	var inventory models.Inventory
	if err := query.First(&inventory).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"available": false,
			"message": "Product not found in inventory",
		})
	}
	
	available := inventory.Quantity - inventory.ReservedQty >= quantityInt
	
	return c.JSON(fiber.Map{
		"available": available,
		"quantity": inventory.Quantity,
		"reserved": inventory.ReservedQty,
		"available_quantity": inventory.Quantity - inventory.ReservedQty,
		"requested_quantity": quantityInt,
	})
}

func getProductInventory(c *fiber.Ctx) error {
	productID := c.Params("id")
	
	var inventories []models.Inventory
	if err := database.DB.Where("product_id = ?", productID).
		Preload("Warehouse").Preload("Variant").
		Find(&inventories).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch inventory",
		})
	}
	
	return c.JSON(fiber.Map{
		"inventory": inventories,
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

func getInventoryMovements(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	productID := c.Query("product_id")
	warehouseID := c.Query("warehouse_id")
	
	offset := (page - 1) * limit
	
	query := database.DB.Model(&models.InventoryMovement{})
	
	if productID != "" {
		query = query.Where("product_id = ?", productID)
	}
	if warehouseID != "" {
		query = query.Where("warehouse_id = ?", warehouseID)
	}
	
	var movements []models.InventoryMovement
	var total int64
	
	query.Count(&total)
	
	if err := query.Preload("Product").Preload("Variant").Preload("Warehouse").
		Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&movements).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch inventory movements",
		})
	}
	
	return c.JSON(fiber.Map{
		"movements": movements,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func adjustInventory(c *fiber.Ctx) error {
	var req struct {
		ProductID   uint   `json:"product_id" validate:"required"`
		VariantID   *uint  `json:"variant_id"`
		WarehouseID uint   `json:"warehouse_id" validate:"required"`
		Quantity    int    `json:"quantity" validate:"required"`
		Reason      string `json:"reason"`
		Type        string `json:"type" validate:"required,oneof=adjustment stock_in stock_out"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Find or create inventory record
	var inventory models.Inventory
	query := database.DB.Where("product_id = ? AND warehouse_id = ?", req.ProductID, req.WarehouseID)
	if req.VariantID != nil {
		query = query.Where("variant_id = ?", *req.VariantID)
	} else {
		query = query.Where("variant_id IS NULL")
	}
	
	if err := query.First(&inventory).Error; err != nil {
		// Create new inventory record
		inventory = models.Inventory{
			ProductID:   req.ProductID,
			VariantID:   req.VariantID,
			WarehouseID: req.WarehouseID,
			Quantity:    0,
			ReservedQty: 0,
		}
	}
	
	// Start transaction
	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	
	// Update quantity based on type
	switch req.Type {
	case "adjustment":
		inventory.Quantity = req.Quantity
	case "stock_in":
		inventory.Quantity += req.Quantity
	case "stock_out":
		if inventory.Quantity < req.Quantity {
			tx.Rollback()
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error": "Insufficient inventory",
			})
		}
		inventory.Quantity -= req.Quantity
	}
	
	if err := tx.Save(&inventory).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update inventory",
		})
	}
	
	// Create movement record
	movement := models.InventoryMovement{
		ProductID:   req.ProductID,
		VariantID:   req.VariantID,
		WarehouseID: req.WarehouseID,
		Quantity:    req.Quantity,
		Type:        req.Type,
		Reason:      req.Reason,
		NewQuantity: inventory.Quantity,
	}
	
	if err := tx.Create(&movement).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create movement record",
		})
	}
	
	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to commit transaction",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Inventory adjusted successfully",
		"inventory": inventory,
		"movement": movement,
	})
}

func transferInventory(c *fiber.Ctx) error {
	var req struct {
		ProductID      uint   `json:"product_id" validate:"required"`
		VariantID      *uint  `json:"variant_id"`
		FromWarehouseID uint   `json:"from_warehouse_id" validate:"required"`
		ToWarehouseID   uint   `json:"to_warehouse_id" validate:"required"`
		Quantity       int    `json:"quantity" validate:"required"`
		Reason         string `json:"reason"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	if req.FromWarehouseID == req.ToWarehouseID {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Source and destination warehouses cannot be the same",
		})
	}
	
	// Start transaction
	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	
	// Get source inventory
	var fromInventory models.Inventory
	query := tx.Where("product_id = ? AND warehouse_id = ?", req.ProductID, req.FromWarehouseID)
	if req.VariantID != nil {
		query = query.Where("variant_id = ?", *req.VariantID)
	} else {
		query = query.Where("variant_id IS NULL")
	}
	
	if err := query.First(&fromInventory).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Source inventory not found",
		})
	}
	
	if fromInventory.Quantity < req.Quantity {
		tx.Rollback()
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Insufficient inventory in source warehouse",
		})
	}
	
	// Get or create destination inventory
	var toInventory models.Inventory
	query = tx.Where("product_id = ? AND warehouse_id = ?", req.ProductID, req.ToWarehouseID)
	if req.VariantID != nil {
		query = query.Where("variant_id = ?", *req.VariantID)
	} else {
		query = query.Where("variant_id IS NULL")
	}
	
	if err := query.First(&toInventory).Error; err != nil {
		// Create new inventory record
		toInventory = models.Inventory{
			ProductID:   req.ProductID,
			VariantID:   req.VariantID,
			WarehouseID: req.ToWarehouseID,
			Quantity:    0,
			ReservedQty: 0,
		}
	}
	
	// Update quantities
	fromInventory.Quantity -= req.Quantity
	toInventory.Quantity += req.Quantity
	
	if err := tx.Save(&fromInventory).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update source inventory",
		})
	}
	
	if err := tx.Save(&toInventory).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update destination inventory",
		})
	}
	
	// Create movement records
	outMovement := models.InventoryMovement{
		ProductID:   req.ProductID,
		VariantID:   req.VariantID,
		WarehouseID: req.FromWarehouseID,
		Quantity:    -req.Quantity,
		Type:        "transfer_out",
		Reason:      req.Reason,
		NewQuantity: fromInventory.Quantity,
	}
	
	inMovement := models.InventoryMovement{
		ProductID:   req.ProductID,
		VariantID:   req.VariantID,
		WarehouseID: req.ToWarehouseID,
		Quantity:    req.Quantity,
		Type:        "transfer_in",
		Reason:      req.Reason,
		NewQuantity: toInventory.Quantity,
	}
	
	if err := tx.Create(&outMovement).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create outbound movement record",
		})
	}
	
	if err := tx.Create(&inMovement).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create inbound movement record",
		})
	}
	
	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to commit transaction",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Inventory transferred successfully",
		"from_inventory": fromInventory,
		"to_inventory": toInventory,
		"movements": []models.InventoryMovement{outMovement, inMovement},
	})
}

func getWarehouses(c *fiber.Ctx) error {
	var warehouses []models.Warehouse
	if err := database.DB.Find(&warehouses).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch warehouses",
		})
	}
	
	return c.JSON(fiber.Map{
		"warehouses": warehouses,
	})
}

func createWarehouse(c *fiber.Ctx) error {
	var req struct {
		Name     string `json:"name" validate:"required"`
		Address  string `json:"address"`
		City     string `json:"city"`
		Country  string `json:"country"`
		IsActive bool   `json:"is_active"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	warehouse := models.Warehouse{
		Name:     req.Name,
		Address:  req.Address,
		City:     req.City,
		Country:  req.Country,
		IsActive: req.IsActive,
	}
	
	if err := database.DB.Create(&warehouse).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create warehouse",
		})
	}
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Warehouse created successfully",
		"warehouse": warehouse,
	})
}

func getWarehouse(c *fiber.Ctx) error {
	warehouseID := c.Params("id")
	
	var warehouse models.Warehouse
	if err := database.DB.Preload("Inventory.Product").Preload("Inventory.Variant").
		First(&warehouse, warehouseID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Warehouse not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"warehouse": warehouse,
	})
}

func updateWarehouse(c *fiber.Ctx) error {
	warehouseID := c.Params("id")
	
	var req struct {
		Name     string `json:"name"`
		Address  string `json:"address"`
		City     string `json:"city"`
		Country  string `json:"country"`
		IsActive bool   `json:"is_active"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var warehouse models.Warehouse
	if err := database.DB.First(&warehouse, warehouseID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Warehouse not found",
		})
	}
	
	// Update fields
	if req.Name != "" {
		warehouse.Name = req.Name
	}
	if req.Address != "" {
		warehouse.Address = req.Address
	}
	if req.City != "" {
		warehouse.City = req.City
	}
	if req.Country != "" {
		warehouse.Country = req.Country
	}
	warehouse.IsActive = req.IsActive
	
	if err := database.DB.Save(&warehouse).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update warehouse",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Warehouse updated successfully",
		"warehouse": warehouse,
	})
}

func deleteWarehouse(c *fiber.Ctx) error {
	warehouseID := c.Params("id")
	
	// Check if warehouse has inventory
	var count int64
	database.DB.Model(&models.Inventory{}).Where("warehouse_id = ?", warehouseID).Count(&count)
	if count > 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot delete warehouse with existing inventory",
		})
	}
	
	if err := database.DB.Delete(&models.Warehouse{}, warehouseID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete warehouse",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Warehouse deleted successfully",
	})
}

func getInventoryStats(c *fiber.Ctx) error {
	var stats struct {
		TotalProducts     int64   `json:"total_products"`
		TotalWarehouses   int64   `json:"total_warehouses"`
		TotalInventory    int64   `json:"total_inventory"`
		ReservedInventory int64   `json:"reserved_inventory"`
		AvailableInventory int64  `json:"available_inventory"`
		LowStockItems     int64   `json:"low_stock_items"`
		OutOfStockItems   int64   `json:"out_of_stock_items"`
		TotalValue        float64 `json:"total_value"`
	}
	
	// Count products
	database.DB.Model(&models.Product{}).Where("is_active = ?", true).Count(&stats.TotalProducts)
	
	// Count warehouses
	database.DB.Model(&models.Warehouse{}).Where("is_active = ?", true).Count(&stats.TotalWarehouses)
	
	// Inventory counts
	database.DB.Model(&models.Inventory{}).Select("COALESCE(SUM(quantity), 0)").Scan(&stats.TotalInventory)
	database.DB.Model(&models.Inventory{}).Select("COALESCE(SUM(reserved_qty), 0)").Scan(&stats.ReservedInventory)
	stats.AvailableInventory = stats.TotalInventory - stats.ReservedInventory
	
	// Low stock and out of stock
	database.DB.Model(&models.Inventory{}).Where("(quantity - reserved_qty) <= 10").Count(&stats.LowStockItems)
	database.DB.Model(&models.Inventory{}).Where("(quantity - reserved_qty) <= 0").Count(&stats.OutOfStockItems)
	
	// Calculate total value (simplified - using average price)
	database.DB.Model(&models.Inventory{}).
		Joins("JOIN products ON inventory.product_id = products.id").
		Select("COALESCE(SUM(inventory.quantity * products.price), 0)").
		Scan(&stats.TotalValue)
	
	return c.JSON(fiber.Map{
		"stats": stats,
	})
}

func bulkUpdateInventory(c *fiber.Ctx) error {
	var req struct {
		Updates []struct {
			ProductID   uint   `json:"product_id" validate:"required"`
			VariantID   *uint  `json:"variant_id"`
			WarehouseID uint   `json:"warehouse_id" validate:"required"`
			Quantity    int    `json:"quantity" validate:"required"`
			Reason      string `json:"reason"`
		} `json:"updates" validate:"required"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Start transaction
	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
		}
	}()
	
	var results []fiber.Map
	
	for _, update := range req.Updates {
		// Find or create inventory record
		var inventory models.Inventory
		query := tx.Where("product_id = ? AND warehouse_id = ?", update.ProductID, update.WarehouseID)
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
				Quantity:    0,
				ReservedQty: 0,
			}
		}
		
		oldQuantity := inventory.Quantity
		inventory.Quantity = update.Quantity
		
		if err := tx.Save(&inventory).Error; err != nil {
			tx.Rollback()
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": fmt.Sprintf("Failed to update inventory for product %d", update.ProductID),
			})
		}
		
		// Create movement record
		movement := models.InventoryMovement{
			ProductID:   update.ProductID,
			VariantID:   update.VariantID,
			WarehouseID: update.WarehouseID,
			Quantity:    update.Quantity - oldQuantity,
			Type:        "bulk_update",
			Reason:      update.Reason,
			NewQuantity: inventory.Quantity,
		}
		
		if err := tx.Create(&movement).Error; err != nil {
			tx.Rollback()
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": fmt.Sprintf("Failed to create movement record for product %d", update.ProductID),
			})
		}
		
		results = append(results, fiber.Map{
			"product_id": update.ProductID,
			"warehouse_id": update.WarehouseID,
			"old_quantity": oldQuantity,
			"new_quantity": inventory.Quantity,
			"movement_id": movement.ID,
		})
	}
	
	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to commit transaction",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Bulk update completed successfully",
		"results": results,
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
		"report": report,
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
		"movements": movements,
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
		"low_stock_items": report,
		"threshold": threshold,
	})
}

