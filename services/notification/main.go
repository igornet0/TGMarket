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

// Notification types
type NotificationType string

const (
	EmailNotification    NotificationType = "email"
	SMSNotification      NotificationType = "sms"
	PushNotification     NotificationType = "push"
	TelegramNotification NotificationType = "telegram"
	WebhookNotification  NotificationType = "webhook"
)

// Notification status
type NotificationStatus string

const (
	NotificationPending    NotificationStatus = "pending"
	NotificationSent       NotificationStatus = "sent"
	NotificationFailed      NotificationStatus = "failed"
	NotificationDelivered   NotificationStatus = "delivered"
	NotificationRead        NotificationStatus = "read"
)

// Notification template
type NotificationTemplate struct {
	ID          uint             `json:"id" gorm:"primarykey"`
	Name        string           `json:"name" gorm:"uniqueIndex;not null"`
	Type        NotificationType `json:"type" gorm:"not null"`
	Subject     string           `json:"subject"`
	Body        string           `json:"body" gorm:"type:text"`
	Variables   json.RawMessage  `json:"variables"`
	IsActive    bool             `json:"is_active" gorm:"default:true"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

// Notification queue
type NotificationQueue struct {
	ID           uint               `json:"id" gorm:"primarykey"`
	UserID       *uint              `json:"user_id"`
	Email        string             `json:"email"`
	Phone        string             `json:"phone"`
	Type         NotificationType   `json:"type" gorm:"not null"`
	TemplateID   *uint              `json:"template_id"`
	Subject      string             `json:"subject"`
	Body         string             `json:"body" gorm:"type:text"`
	Status       NotificationStatus `json:"status" gorm:"default:'pending'"`
	Priority     int                `json:"priority" gorm:"default:0"`
	RetryCount   int                `json:"retry_count" gorm:"default:0"`
	MaxRetries   int                `json:"max_retries" gorm:"default:3"`
	Metadata     json.RawMessage    `json:"metadata"`
	ScheduledAt  *time.Time         `json:"scheduled_at"`
	SentAt       *time.Time         `json:"sent_at"`
	DeliveredAt  *time.Time         `json:"delivered_at"`
	ReadAt       *time.Time         `json:"read_at"`
	ErrorMessage string             `json:"error_message"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
	
	// Relations
	User     *models.User              `json:"user,omitempty" gorm:"foreignKey:UserID"`
	Template *NotificationTemplate     `json:"template,omitempty" gorm:"foreignKey:TemplateID"`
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
		&NotificationTemplate{},
		&NotificationQueue{},
		&models.User{},
	); err != nil {
		logger.Fatal("Failed to run migrations:", err)
	}
	
	// Create default templates
	createDefaultTemplates()
	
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
	
	// Start background processor
	go processNotificationQueue()
	
	// Start server
	logger.Printf("Notification service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Public webhook routes
	webhooks := api.Group("/webhooks")
	webhooks.Post("/email/delivery", emailDeliveryWebhook)
	webhooks.Post("/sms/delivery", smsDeliveryWebhook)
	webhooks.Post("/push/delivery", pushDeliveryWebhook)
	
	// Protected routes
	api.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	
	// Notification routes
	notifications := api.Group("/notifications")
	notifications.Get("/", getNotifications)
	notifications.Get("/:id", getNotification)
	notifications.Post("/send", sendNotification)
	notifications.Post("/mark-read/:id", markNotificationRead)
	notifications.Delete("/:id", deleteNotification)
	
	// Template routes
	templates := api.Group("/templates")
	templates.Get("/", getTemplates)
	templates.Post("/", createTemplate)
	templates.Get("/:id", getTemplate)
	templates.Put("/:id", updateTemplate)
	templates.Delete("/:id", deleteTemplate)
	
	// Admin routes
	admin := api.Group("/admin")
	admin.Use(middleware.AdminMiddleware())
	admin.Get("/notifications", getAllNotifications)
	admin.Get("/notifications/stats", getNotificationStats)
	admin.Post("/notifications/bulk-send", bulkSendNotifications)
	admin.Post("/notifications/test", testNotification)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "notification",
		})
	})
}

func getNotifications(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	status := c.Query("status")
	
	offset := (page - 1) * limit
	
	query := database.DB.Where("user_id = ?", userID)
	if status != "" {
		query = query.Where("status = ?", status)
	}
	
	var notifications []NotificationQueue
	var total int64
	
	query.Model(&NotificationQueue{}).Count(&total)
	
	if err := query.Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&notifications).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch notifications",
		})
	}
	
	return c.JSON(fiber.Map{
		"notifications": notifications,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getNotification(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	notificationID := c.Params("id")
	
	var notification NotificationQueue
	if err := database.DB.Where("id = ? AND user_id = ?", notificationID, userID).
		Preload("Template").First(&notification).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Notification not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"notification": notification,
	})
}

func sendNotification(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var req struct {
		Type       NotificationType `json:"type" validate:"required"`
		TemplateID *uint            `json:"template_id"`
		Subject    string           `json:"subject"`
		Body       string           `json:"body"`
		Variables  json.RawMessage  `json:"variables"`
		Priority   int              `json:"priority"`
		ScheduledAt *time.Time      `json:"scheduled_at"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Get user info
	var user models.User
	if err := database.DB.First(&user, userID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "User not found",
		})
	}
	
	// Get template if provided
	var template *NotificationTemplate
	if req.TemplateID != nil {
		var t NotificationTemplate
		if err := database.DB.First(&t, *req.TemplateID).Error; err != nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error": "Template not found",
			})
		}
		template = &t
	}
	
	// Prepare notification
	notification := NotificationQueue{
		UserID:      &userID,
		Email:       user.Email,
		Phone:       user.Phone,
		Type:        req.Type,
		TemplateID:  req.TemplateID,
		Subject:     req.Subject,
		Body:        req.Body,
		Priority:    req.Priority,
		ScheduledAt: req.ScheduledAt,
		Status:      NotificationPending,
		MaxRetries:  3,
	}
	
	// Process template if provided
	if template != nil {
		notification.Subject = template.Subject
		notification.Body = template.Body
		
		// TODO: Process template variables
		if req.Variables != nil {
			notification.Metadata = req.Variables
		}
	}
	
	if err := database.DB.Create(&notification).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create notification",
		})
	}
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Notification queued successfully",
		"notification": fiber.Map{
			"id":         notification.ID,
			"type":       notification.Type,
			"status":     notification.Status,
			"created_at": notification.CreatedAt,
		},
	})
}

func markNotificationRead(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	notificationID := c.Params("id")
	
	var notification NotificationQueue
	if err := database.DB.Where("id = ? AND user_id = ?", notificationID, userID).First(&notification).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Notification not found",
		})
	}
	
	now := time.Now()
	notification.ReadAt = &now
	notification.Status = NotificationRead
	
	if err := database.DB.Save(&notification).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to mark notification as read",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Notification marked as read",
	})
}

func deleteNotification(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	notificationID := c.Params("id")
	
	if err := database.DB.Where("id = ? AND user_id = ?", notificationID, userID).Delete(&NotificationQueue{}).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Notification not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Notification deleted successfully",
	})
}

func getTemplates(c *fiber.Ctx) error {
	var templates []NotificationTemplate
	if err := database.DB.Where("is_active = ?", true).Find(&templates).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch templates",
		})
	}
	
	return c.JSON(fiber.Map{
		"templates": templates,
	})
}

func createTemplate(c *fiber.Ctx) error {
	var req struct {
		Name      string           `json:"name" validate:"required"`
		Type      NotificationType `json:"type" validate:"required"`
		Subject   string           `json:"subject"`
		Body      string           `json:"body" validate:"required"`
		Variables json.RawMessage  `json:"variables"`
		IsActive  bool             `json:"is_active"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	template := NotificationTemplate{
		Name:      req.Name,
		Type:      req.Type,
		Subject:   req.Subject,
		Body:      req.Body,
		Variables: req.Variables,
		IsActive:  req.IsActive,
	}
	
	if err := database.DB.Create(&template).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create template",
		})
	}
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Template created successfully",
		"template": template,
	})
}

func getTemplate(c *fiber.Ctx) error {
	templateID := c.Params("id")
	
	var template NotificationTemplate
	if err := database.DB.First(&template, templateID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Template not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"template": template,
	})
}

func updateTemplate(c *fiber.Ctx) error {
	templateID := c.Params("id")
	
	var req struct {
		Name      string           `json:"name"`
		Type      NotificationType `json:"type"`
		Subject   string           `json:"subject"`
		Body      string           `json:"body"`
		Variables json.RawMessage  `json:"variables"`
		IsActive  bool             `json:"is_active"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var template NotificationTemplate
	if err := database.DB.First(&template, templateID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Template not found",
		})
	}
	
	// Update fields
	if req.Name != "" {
		template.Name = req.Name
	}
	if req.Type != "" {
		template.Type = req.Type
	}
	if req.Subject != "" {
		template.Subject = req.Subject
	}
	if req.Body != "" {
		template.Body = req.Body
	}
	if req.Variables != nil {
		template.Variables = req.Variables
	}
	template.IsActive = req.IsActive
	
	if err := database.DB.Save(&template).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update template",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Template updated successfully",
		"template": template,
	})
}

func deleteTemplate(c *fiber.Ctx) error {
	templateID := c.Params("id")
	
	if err := database.DB.Delete(&NotificationTemplate{}, templateID).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to delete template",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Template deleted successfully",
	})
}

func getAllNotifications(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	status := c.Query("status")
	notificationType := c.Query("type")
	
	offset := (page - 1) * limit
	
	query := database.DB.Model(&NotificationQueue{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if notificationType != "" {
		query = query.Where("type = ?", notificationType)
	}
	
	var notifications []NotificationQueue
	var total int64
	
	query.Count(&total)
	
	if err := query.Preload("User").Preload("Template").
		Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&notifications).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch notifications",
		})
	}
	
	return c.JSON(fiber.Map{
		"notifications": notifications,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getNotificationStats(c *fiber.Ctx) error {
	var stats struct {
		TotalNotifications     int64 `json:"total_notifications"`
		PendingNotifications   int64 `json:"pending_notifications"`
		SentNotifications      int64 `json:"sent_notifications"`
		FailedNotifications     int64 `json:"failed_notifications"`
		DeliveredNotifications int64 `json:"delivered_notifications"`
		ReadNotifications      int64 `json:"read_notifications"`
		TypeStats              map[string]int64 `json:"type_stats"`
	}
	
	// Count notifications by status
	database.DB.Model(&NotificationQueue{}).Count(&stats.TotalNotifications)
	database.DB.Model(&NotificationQueue{}).Where("status = ?", NotificationPending).Count(&stats.PendingNotifications)
	database.DB.Model(&NotificationQueue{}).Where("status = ?", NotificationSent).Count(&stats.SentNotifications)
	database.DB.Model(&NotificationQueue{}).Where("status = ?", NotificationFailed).Count(&stats.FailedNotifications)
	database.DB.Model(&NotificationQueue{}).Where("status = ?", NotificationDelivered).Count(&stats.DeliveredNotifications)
	database.DB.Model(&NotificationQueue{}).Where("status = ?", NotificationRead).Count(&stats.ReadNotifications)
	
	// Type stats
	stats.TypeStats = make(map[string]int64)
	types := []NotificationType{EmailNotification, SMSNotification, PushNotification, TelegramNotification, WebhookNotification}
	for _, notificationType := range types {
		var count int64
		database.DB.Model(&NotificationQueue{}).Where("type = ?", notificationType).Count(&count)
		stats.TypeStats[string(notificationType)] = count
	}
	
	return c.JSON(fiber.Map{
		"stats": stats,
	})
}

func bulkSendNotifications(c *fiber.Ctx) error {
	var req struct {
		UserIDs    []uint           `json:"user_ids" validate:"required"`
		Type       NotificationType `json:"type" validate:"required"`
		TemplateID *uint            `json:"template_id"`
		Subject    string           `json:"subject"`
		Body       string           `json:"body"`
		Variables  json.RawMessage  `json:"variables"`
		Priority   int              `json:"priority"`
		ScheduledAt *time.Time      `json:"scheduled_at"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Get users
	var users []models.User
	if err := database.DB.Where("id IN ?", req.UserIDs).Find(&users).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch users",
		})
	}
	
	var notifications []NotificationQueue
	
	for _, user := range users {
		notification := NotificationQueue{
			UserID:      &user.ID,
			Email:       user.Email,
			Phone:       user.Phone,
			Type:        req.Type,
			TemplateID:  req.TemplateID,
			Subject:     req.Subject,
			Body:        req.Body,
			Priority:    req.Priority,
			ScheduledAt: req.ScheduledAt,
			Status:      NotificationPending,
			MaxRetries:  3,
		}
		
		if req.Variables != nil {
			notification.Metadata = req.Variables
		}
		
		notifications = append(notifications, notification)
	}
	
	if err := database.DB.Create(&notifications).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create notifications",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Bulk notifications queued successfully",
		"count": len(notifications),
	})
}

func testNotification(c *fiber.Ctx) error {
	var req struct {
		Type       NotificationType `json:"type" validate:"required"`
		Email      string           `json:"email"`
		Phone      string           `json:"phone"`
		Subject    string           `json:"subject"`
		Body       string           `json:"body"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	// Create test notification
	notification := NotificationQueue{
		Email:    req.Email,
		Phone:    req.Phone,
		Type:     req.Type,
		Subject:  req.Subject,
		Body:     req.Body,
		Priority: 1,
		Status:   NotificationPending,
		MaxRetries: 1,
	}
	
	if err := database.DB.Create(&notification).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to create test notification",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Test notification created successfully",
		"notification_id": notification.ID,
	})
}

// Webhook handlers
func emailDeliveryWebhook(c *fiber.Ctx) error {
	// TODO: Implement email delivery webhook
	return c.JSON(fiber.Map{"status": "ok"})
}

func smsDeliveryWebhook(c *fiber.Ctx) error {
	// TODO: Implement SMS delivery webhook
	return c.JSON(fiber.Map{"status": "ok"})
}

func pushDeliveryWebhook(c *fiber.Ctx) error {
	// TODO: Implement push delivery webhook
	return c.JSON(fiber.Map{"status": "ok"})
}

// Background processor
func processNotificationQueue() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	
	for range ticker.C {
		processPendingNotifications()
	}
}

func processPendingNotifications() {
	var notifications []NotificationQueue
	if err := database.DB.Where("status = ? AND (scheduled_at IS NULL OR scheduled_at <= ?)", 
		NotificationPending, time.Now()).
		Order("priority DESC, created_at ASC").
		Limit(100).Find(&notifications).Error; err != nil {
		log.Printf("Failed to fetch pending notifications: %v", err)
		return
	}
	
	for _, notification := range notifications {
		go processNotification(notification)
	}
}

func processNotification(notification NotificationQueue) {
	var err error
	
	switch notification.Type {
	case EmailNotification:
		err = sendEmailNotification(notification)
	case SMSNotification:
		err = sendSMSNotification(notification)
	case PushNotification:
		err = sendPushNotification(notification)
	case TelegramNotification:
		err = sendTelegramNotification(notification)
	case WebhookNotification:
		err = sendWebhookNotification(notification)
	default:
		err = fmt.Errorf("unsupported notification type: %s", notification.Type)
	}
	
	// Update notification status
	now := time.Now()
	if err != nil {
		notification.Status = NotificationFailed
		notification.ErrorMessage = err.Error()
		notification.RetryCount++
		
		if notification.RetryCount >= notification.MaxRetries {
			// Max retries reached, mark as failed permanently
		} else {
			// Schedule retry
			retryDelay := time.Duration(notification.RetryCount) * 5 * time.Minute
			scheduledAt := now.Add(retryDelay)
			notification.ScheduledAt = &scheduledAt
			notification.Status = NotificationPending
		}
	} else {
		notification.Status = NotificationSent
		notification.SentAt = &now
	}
	
	database.DB.Save(&notification)
}

// Notification sender implementations
func sendEmailNotification(notification NotificationQueue) error {
	// TODO: Implement email sending (SMTP, SendGrid, etc.)
	log.Printf("Sending email notification to %s: %s", notification.Email, notification.Subject)
	return nil
}

func sendSMSNotification(notification NotificationQueue) error {
	// TODO: Implement SMS sending (Twilio, etc.)
	log.Printf("Sending SMS notification to %s: %s", notification.Phone, notification.Body)
	return nil
}

func sendPushNotification(notification NotificationQueue) error {
	// TODO: Implement push notification sending (FCM, APNS, etc.)
	log.Printf("Sending push notification to user %d: %s", *notification.UserID, notification.Body)
	return nil
}

func sendTelegramNotification(notification NotificationQueue) error {
	// TODO: Implement Telegram notification sending
	log.Printf("Sending Telegram notification to user %d: %s", *notification.UserID, notification.Body)
	return nil
}

func sendWebhookNotification(notification NotificationQueue) error {
	// TODO: Implement webhook notification sending
	log.Printf("Sending webhook notification: %s", notification.Body)
	return nil
}

// Create default notification templates
func createDefaultTemplates() {
	templates := []NotificationTemplate{
		{
			Name:    "welcome_email",
			Type:    EmailNotification,
			Subject: "Welcome to TGMarket!",
			Body:    "Welcome {{user_name}}! Thank you for joining TGMarket. We're excited to have you on board!",
			IsActive: true,
		},
		{
			Name:    "order_confirmation",
			Type:    EmailNotification,
			Subject: "Order Confirmation - {{order_number}}",
			Body:    "Hi {{user_name}}, your order {{order_number}} has been confirmed. Total: ${{total_amount}}",
			IsActive: true,
		},
		{
			Name:    "order_shipped",
			Type:    EmailNotification,
			Subject: "Your Order Has Been Shipped - {{order_number}}",
			Body:    "Hi {{user_name}}, your order {{order_number}} has been shipped. Tracking: {{tracking_number}}",
			IsActive: true,
		},
		{
			Name:    "password_reset",
			Type:    EmailNotification,
			Subject: "Password Reset Request",
			Body:    "Hi {{user_name}}, click the link to reset your password: {{reset_link}}",
			IsActive: true,
		},
		{
			Name:    "low_stock_alert",
			Type:    EmailNotification,
			Subject: "Low Stock Alert - {{product_name}}",
			Body:    "Product {{product_name}} is running low on stock. Current quantity: {{quantity}}",
			IsActive: true,
		},
	}
	
	for _, template := range templates {
		var existing NotificationTemplate
		if err := database.DB.Where("name = ?", template.Name).First(&existing).Error; err != nil {
			database.DB.Create(&template)
		}
	}
}

