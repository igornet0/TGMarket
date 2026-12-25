package main

import (
	"log"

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
	logger.Printf("User service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Protected routes
	api.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	
	// User routes
	users := api.Group("/users")
	users.Get("/me", getMe)
	users.Put("/me", updateMe)
	users.Delete("/me", deleteMe)
	
	// Address routes
	addresses := api.Group("/addresses")
	addresses.Get("/", getAddresses)
	addresses.Post("/", createAddress)
	addresses.Get("/:id", getAddress)
	addresses.Put("/:id", updateAddress)
	addresses.Delete("/:id", deleteAddress)
	addresses.Put("/:id/set-default", setDefaultAddress)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "user",
		})
	})
}

func getMe(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var user models.User
	if err := database.DB.Preload("Addresses").First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"user": fiber.Map{
			"id":         user.ID,
			"email":      user.Email,
			"username":   user.Username,
			"first_name": user.FirstName,
			"last_name":  user.LastName,
			"phone":      user.Phone,
			"role":       user.Role,
			"is_active":  user.IsActive,
			"addresses":  user.Addresses,
			"created_at": user.CreatedAt,
			"updated_at": user.UpdatedAt,
		},
	})
}

func updateMe(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var req struct {
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Phone     string `json:"phone"`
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
	if req.FirstName != "" {
		user.FirstName = req.FirstName
	}
	if req.LastName != "" {
		user.LastName = req.LastName
	}
	if req.Phone != "" {
		user.Phone = req.Phone
	}
	
	if err := database.DB.Save(&user).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update user",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "User updated successfully",
		"user": fiber.Map{
			"id":         user.ID,
			"email":      user.Email,
			"username":   user.Username,
			"first_name": user.FirstName,
			"last_name":  user.LastName,
			"phone":      user.Phone,
			"role":       user.Role,
			"is_active":  user.IsActive,
			"updated_at": user.UpdatedAt,
		},
	})
}

func deleteMe(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	if err := database.DB.Delete(&models.User{}, userID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete user",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "User deleted successfully",
	})
}

func getAddresses(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var addresses []models.Address
	if err := database.DB.Where("user_id = ?", userID).Find(&addresses).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch addresses",
		})
	}
	
	return c.JSON(fiber.Map{
		"addresses": addresses,
	})
}

func createAddress(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var req struct {
		Title       string `json:"title" validate:"required"`
		Country     string `json:"country" validate:"required"`
		City        string `json:"city" validate:"required"`
		Street      string `json:"street" validate:"required"`
		HouseNumber string `json:"house_number" validate:"required"`
		Apartment   string `json:"apartment"`
		PostalCode  string `json:"postal_code"`
		IsDefault   bool   `json:"is_default"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// If this is set as default, unset other default addresses
	if req.IsDefault {
		database.DB.Model(&models.Address{}).Where("user_id = ?", userID).Update("is_default", false)
	}
	
	address := models.Address{
		UserID:      userID,
		Title:       req.Title,
		Country:     req.Country,
		City:        req.City,
		Street:      req.Street,
		HouseNumber: req.HouseNumber,
		Apartment:   req.Apartment,
		PostalCode:  req.PostalCode,
		IsDefault:   req.IsDefault,
	}
	
	if err := database.DB.Create(&address).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create address",
		})
	}
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Address created successfully",
		"address": address,
	})
}

func getAddress(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	addressID := c.Params("id")
	
	var address models.Address
	if err := database.DB.Where("id = ? AND user_id = ?", addressID, userID).First(&address).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Address not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"address": address,
	})
}

func updateAddress(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	addressID := c.Params("id")
	
	var req struct {
		Title       string `json:"title"`
		Country     string `json:"country"`
		City        string `json:"city"`
		Street      string `json:"street"`
		HouseNumber string `json:"house_number"`
		Apartment   string `json:"apartment"`
		PostalCode  string `json:"postal_code"`
		IsDefault   bool   `json:"is_default"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var address models.Address
	if err := database.DB.Where("id = ? AND user_id = ?", addressID, userID).First(&address).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Address not found",
		})
	}
	
	// If this is set as default, unset other default addresses
	if req.IsDefault {
		database.DB.Model(&models.Address{}).Where("user_id = ? AND id != ?", userID, addressID).Update("is_default", false)
	}
	
	// Update fields
	if req.Title != "" {
		address.Title = req.Title
	}
	if req.Country != "" {
		address.Country = req.Country
	}
	if req.City != "" {
		address.City = req.City
	}
	if req.Street != "" {
		address.Street = req.Street
	}
	if req.HouseNumber != "" {
		address.HouseNumber = req.HouseNumber
	}
	if req.Apartment != "" {
		address.Apartment = req.Apartment
	}
	if req.PostalCode != "" {
		address.PostalCode = req.PostalCode
	}
	address.IsDefault = req.IsDefault
	
	if err := database.DB.Save(&address).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update address",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Address updated successfully",
		"address": address,
	})
}

func deleteAddress(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	addressID := c.Params("id")
	
	if err := database.DB.Where("id = ? AND user_id = ?", addressID, userID).Delete(&models.Address{}).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete address",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Address deleted successfully",
	})
}

func setDefaultAddress(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	addressID := c.Params("id")
	
	// First, unset all default addresses for this user
	if err := database.DB.Model(&models.Address{}).Where("user_id = ?", userID).Update("is_default", false).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update addresses",
		})
	}
	
	// Then set the specified address as default
	if err := database.DB.Model(&models.Address{}).Where("id = ? AND user_id = ?", addressID, userID).Update("is_default", true).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Address not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Default address updated successfully",
	})
}

