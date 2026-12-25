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
		&models.Cart{},
		&models.CartItem{},
		&models.Product{},
		&models.ProductVariant{},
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
	logger.Printf("Cart service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Protected routes
	api.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	
	// Cart routes
	cart := api.Group("/cart")
	cart.Get("/", getCart)
	cart.Post("/items", addToCart)
	cart.Put("/items/:id", updateCartItem)
	cart.Delete("/items/:id", removeFromCart)
	cart.Delete("/", clearCart)
	cart.Post("/merge", mergeCart)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "cart",
		})
	})
}

func getCart(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var cart models.Cart
	if err := database.DB.Where("user_id = ?", userID).
		Preload("Items.Product").
		Preload("Items.Variant").
		First(&cart).Error; err != nil {
		// Create new cart if doesn't exist
		cart = models.Cart{
			UserID: userID,
		}
		if err := database.DB.Create(&cart).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to create cart",
			})
		}
	}
	
	// Calculate totals
	var subtotal float64
	for _, item := range cart.Items {
		subtotal += item.Price * float64(item.Quantity)
	}
	
	return c.JSON(fiber.Map{
		"cart": cart,
		"totals": fiber.Map{
			"subtotal": subtotal,
			"items_count": len(cart.Items),
		},
	})
}

func addToCart(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var req struct {
		ProductID uint   `json:"product_id" validate:"required"`
		VariantID *uint  `json:"variant_id"`
		Quantity  int    `json:"quantity" validate:"required,min=1"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Get or create cart
	var cart models.Cart
	if err := database.DB.Where("user_id = ?", userID).First(&cart).Error; err != nil {
		cart = models.Cart{UserID: userID}
		if err := database.DB.Create(&cart).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to create cart",
			})
		}
	}
	
	// Get product to get current price
	var product models.Product
	if err := database.DB.First(&product, req.ProductID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Product not found",
		})
	}
	
	// Check if item already exists in cart
	var existingItem models.CartItem
	query := database.DB.Where("cart_id = ? AND product_id = ?", cart.ID, req.ProductID)
	if req.VariantID != nil {
		query = query.Where("variant_id = ?", *req.VariantID)
	} else {
		query = query.Where("variant_id IS NULL")
	}
	
	if err := query.First(&existingItem).Error; err == nil {
		// Update existing item
		existingItem.Quantity += req.Quantity
		existingItem.Price = product.Price
		if err := database.DB.Save(&existingItem).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to update cart item",
			})
		}
	} else {
		// Create new cart item
		cartItem := models.CartItem{
			CartID:    cart.ID,
			ProductID: req.ProductID,
			VariantID: req.VariantID,
			Quantity:  req.Quantity,
			Price:     product.Price,
		}
		if err := database.DB.Create(&cartItem).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to add item to cart",
			})
		}
	}
	
	return c.JSON(fiber.Map{
		"message": "Item added to cart successfully",
	})
}

func updateCartItem(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	itemID := c.Params("id")
	
	var req struct {
		Quantity int `json:"quantity" validate:"required,min=0"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Find cart item
	var cartItem models.CartItem
	if err := database.DB.Joins("JOIN carts ON cart_items.cart_id = carts.id").
		Where("cart_items.id = ? AND carts.user_id = ?", itemID, userID).
		First(&cartItem).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Cart item not found",
		})
	}
	
	if req.Quantity == 0 {
		// Remove item from cart
		if err := database.DB.Delete(&cartItem).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to remove item from cart",
			})
		}
		return c.JSON(fiber.Map{
			"message": "Item removed from cart",
		})
	}
	
	// Update quantity
	cartItem.Quantity = req.Quantity
	if err := database.DB.Save(&cartItem).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update cart item",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Cart item updated successfully",
	})
}

func removeFromCart(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	itemID := c.Params("id")
	
	// Find and delete cart item
	if err := database.DB.Joins("JOIN carts ON cart_items.cart_id = carts.id").
		Where("cart_items.id = ? AND carts.user_id = ?", itemID, userID).
		Delete(&models.CartItem{}).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Cart item not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Item removed from cart successfully",
	})
}

func clearCart(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	// Find cart and delete all items
	var cart models.Cart
	if err := database.DB.Where("user_id = ?", userID).First(&cart).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Cart not found",
		})
	}
	
	if err := database.DB.Where("cart_id = ?", cart.ID).Delete(&models.CartItem{}).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to clear cart",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Cart cleared successfully",
	})
}

func mergeCart(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var req struct {
		SessionCart []struct {
			ProductID uint   `json:"product_id"`
			VariantID *uint  `json:"variant_id"`
			Quantity  int    `json:"quantity"`
		} `json:"session_cart"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Get or create user cart
	var cart models.Cart
	if err := database.DB.Where("user_id = ?", userID).First(&cart).Error; err != nil {
		cart = models.Cart{UserID: userID}
		if err := database.DB.Create(&cart).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "Failed to create cart",
			})
		}
	}
	
	// Merge session cart items
	for _, sessionItem := range req.SessionCart {
		// Get product price
		var product models.Product
		if err := database.DB.First(&product, sessionItem.ProductID).Error; err != nil {
			continue // Skip invalid products
		}
		
		// Check if item already exists
		var existingItem models.CartItem
		query := database.DB.Where("cart_id = ? AND product_id = ?", cart.ID, sessionItem.ProductID)
		if sessionItem.VariantID != nil {
			query = query.Where("variant_id = ?", *sessionItem.VariantID)
		} else {
			query = query.Where("variant_id IS NULL")
		}
		
		if err := query.First(&existingItem).Error; err == nil {
			// Update existing item
			existingItem.Quantity += sessionItem.Quantity
			existingItem.Price = product.Price
			database.DB.Save(&existingItem)
		} else {
			// Create new item
			cartItem := models.CartItem{
				CartID:    cart.ID,
				ProductID: sessionItem.ProductID,
				VariantID: sessionItem.VariantID,
				Quantity:  sessionItem.Quantity,
				Price:     product.Price,
			}
			database.DB.Create(&cartItem)
		}
	}
	
	return c.JSON(fiber.Map{
		"message": "Cart merged successfully",
	})
}

