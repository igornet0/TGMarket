package main

import (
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
		&models.Category{},
		&models.Product{},
		&models.ProductImage{},
		&models.ProductVariant{},
		&models.Warehouse{},
		&models.Inventory{},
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
	logger.Printf("Product service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Public routes
	api.Get("/categories", getCategories)
	api.Get("/categories/:id", getCategory)
	api.Get("/products", getProducts)
	api.Get("/products/:id", getProduct)
	api.Get("/products/search", searchProducts)
	
	// Protected routes (admin only)
	admin := api.Group("/admin")
	admin.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	admin.Use(middleware.AdminMiddleware())
	
	// Category management
	admin.Post("/categories", createCategory)
	admin.Put("/categories/:id", updateCategory)
	admin.Delete("/categories/:id", deleteCategory)
	
	// Product management
	admin.Post("/products", createProduct)
	admin.Put("/products/:id", updateProduct)
	admin.Delete("/products/:id", deleteProduct)
	admin.Post("/products/:id/images", addProductImage)
	admin.Delete("/products/:id/images/:imageId", deleteProductImage)
	
	// Inventory management
	admin.Get("/inventory", getInventory)
	admin.Post("/inventory", updateInventory)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "product",
		})
	})
}

func getCategories(c *fiber.Ctx) error {
	var categories []models.Category
	if err := database.DB.Where("is_active = ?", true).Preload("Children").Find(&categories).Error; err != nil {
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
	if err := database.DB.Where("id = ? AND is_active = ?", categoryID, true).Preload("Children").Preload("Products").First(&category).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Category not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"category": category,
	})
}

func getProducts(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	categoryID := c.Query("category_id")
	
	offset := (page - 1) * limit
	
	query := database.DB.Where("is_active = ?", true)
	
	if categoryID != "" {
		query = query.Where("category_id = ?", categoryID)
	}
	
	var products []models.Product
	var total int64
	
	query.Model(&models.Product{}).Count(&total)
	
	if err := query.Preload("Category").Preload("Images").Offset(offset).Limit(limit).Find(&products).Error; err != nil {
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
	if err := database.DB.Where("id = ? AND is_active = ?", productID, true).
		Preload("Category").
		Preload("Images").
		Preload("Variants").
		Preload("Inventory").
		First(&product).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"product": product,
	})
}

func searchProducts(c *fiber.Ctx) error {
	query := c.Query("q")
	if query == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Search query is required",
		})
	}
	
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset := (page - 1) * limit
	
	var products []models.Product
	var total int64
	
	searchQuery := database.DB.Where("is_active = ? AND (name ILIKE ? OR description ILIKE ? OR tags ILIKE ?)", 
		true, "%"+query+"%", "%"+query+"%", "%"+query+"%")
	
	searchQuery.Model(&models.Product{}).Count(&total)
	
	if err := searchQuery.Preload("Category").Preload("Images").
		Offset(offset).Limit(limit).Find(&products).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to search products",
		})
	}
	
	return c.JSON(fiber.Map{
		"products": products,
		"query": query,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func createCategory(c *fiber.Ctx) error {
	var req struct {
		Name        string `json:"name" validate:"required"`
		Slug        string `json:"slug" validate:"required"`
		Description string `json:"description"`
		ImageURL    string `json:"image_url"`
		ParentID    *uint  `json:"parent_id"`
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
		IsActive:    true,
		SortOrder:   req.SortOrder,
	}
	
	if err := database.DB.Create(&category).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create category",
		})
	}
	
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
	
	return c.JSON(fiber.Map{
		"message": "Category updated successfully",
		"category": category,
	})
}

func deleteCategory(c *fiber.Ctx) error {
	categoryID := c.Params("id")
	
	if err := database.DB.Delete(&models.Category{}, categoryID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete category",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Category deleted successfully",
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
		IsActive:     true,
		IsDigital:    req.IsDigital,
		Tags:         req.Tags,
	}
	
	if err := database.DB.Create(&product).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create product",
		})
	}
	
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
	
	return c.JSON(fiber.Map{
		"message": "Product updated successfully",
		"product": product,
	})
}

func deleteProduct(c *fiber.Ctx) error {
	productID := c.Params("id")
	
	if err := database.DB.Delete(&models.Product{}, productID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete product",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Product deleted successfully",
	})
}

func addProductImage(c *fiber.Ctx) error {
	productID := c.Params("id")
	
	var req struct {
		URL       string `json:"url" validate:"required"`
		Alt       string `json:"alt"`
		SortOrder int    `json:"sort_order"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	image := models.ProductImage{
		ProductID: uint(productID),
		URL:       req.URL,
		Alt:       req.Alt,
		SortOrder: req.SortOrder,
	}
	
	if err := database.DB.Create(&image).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to add product image",
		})
	}
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Product image added successfully",
		"image": image,
	})
}

func deleteProductImage(c *fiber.Ctx) error {
	imageID := c.Params("imageId")
	
	if err := database.DB.Delete(&models.ProductImage{}, imageID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete product image",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Product image deleted successfully",
	})
}

func getInventory(c *fiber.Ctx) error {
	var inventory []models.Inventory
	if err := database.DB.Preload("Product").Preload("Variant").Preload("Warehouse").Find(&inventory).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch inventory",
		})
	}
	
	return c.JSON(fiber.Map{
		"inventory": inventory,
	})
}

func updateInventory(c *fiber.Ctx) error {
	var req struct {
		ProductID   uint `json:"product_id" validate:"required"`
		VariantID   *uint `json:"variant_id"`
		WarehouseID uint `json:"warehouse_id" validate:"required"`
		Quantity    int  `json:"quantity" validate:"required"`
		Location    string `json:"location"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var inventory models.Inventory
	if err := database.DB.Where("product_id = ? AND variant_id = ? AND warehouse_id = ?", 
		req.ProductID, req.VariantID, req.WarehouseID).First(&inventory).Error; err != nil {
		// Create new inventory record
		inventory = models.Inventory{
			ProductID:   req.ProductID,
			VariantID:   req.VariantID,
			WarehouseID: req.WarehouseID,
			Quantity:    req.Quantity,
			Location:    req.Location,
		}
		if err := database.DB.Create(&inventory).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to create inventory record",
			})
		}
	} else {
		// Update existing inventory record
		inventory.Quantity = req.Quantity
		inventory.Location = req.Location
		if err := database.DB.Save(&inventory).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to update inventory record",
			})
		}
	}
	
	return c.JSON(fiber.Map{
		"message": "Inventory updated successfully",
		"inventory": inventory,
	})
}

