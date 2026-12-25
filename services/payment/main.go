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
	"github.com/google/uuid"

	"tgmarket/shared/config"
	"tgmarket/shared/database"
	"tgmarket/shared/logger"
	"tgmarket/shared/middleware"
	"tgmarket/shared/models"
)

// Payment providers
type PaymentProvider string

const (
	StripeProvider    PaymentProvider = "stripe"
	PayPalProvider    PaymentProvider = "paypal"
	BinanceProvider   PaymentProvider = "binance"
	TONProvider       PaymentProvider = "ton"
	YooMoneyProvider  PaymentProvider = "yoomoney"
	QiwiProvider      PaymentProvider = "qiwi"
	InternalProvider  PaymentProvider = "internal"
)

// Payment statuses
type PaymentStatus string

const (
	PaymentPending    PaymentStatus = "pending"
	PaymentProcessing PaymentStatus = "processing"
	PaymentCompleted  PaymentStatus = "completed"
	PaymentFailed     PaymentStatus = "failed"
	PaymentCancelled  PaymentStatus = "cancelled"
	PaymentRefunded   PaymentStatus = "refunded"
)

// Payment methods
type PaymentMethod struct {
	ID          uint           `json:"id"`
	Provider    PaymentProvider `json:"provider"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	IsActive    bool           `json:"is_active"`
	Config      json.RawMessage `json:"config"`
}

// Payment transaction
type PaymentTransaction struct {
	ID            uint          `json:"id" gorm:"primarykey"`
	OrderID       uint          `json:"order_id"`
	UserID        uint          `json:"user_id"`
	Provider      PaymentProvider `json:"provider"`
	Amount        float64       `json:"amount"`
	Currency      string        `json:"currency"`
	Status        PaymentStatus `json:"status"`
	PaymentID     string        `json:"payment_id"`     // External payment ID
	TransactionID string        `json:"transaction_id"` // Our internal ID
	PaymentURL    string        `json:"payment_url"`
	CallbackURL   string        `json:"callback_url"`
	WebhookURL    string        `json:"webhook_url"`
	Metadata      json.RawMessage `json:"metadata"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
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
		&PaymentTransaction{},
		&models.Order{},
		&models.User{},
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
	logger.Printf("Payment service starting on port %s", cfg.Port)
	logger.Fatal(app.Listen(":" + cfg.Port))
}

func setupRoutes(app *fiber.App, cfg *config.Config) {
	api := app.Group("/api/v1")
	
	// Public webhook routes (no auth required)
	webhooks := api.Group("/webhooks")
	webhooks.Post("/stripe", stripeWebhook)
	webhooks.Post("/paypal", paypalWebhook)
	webhooks.Post("/binance", binanceWebhook)
	webhooks.Post("/ton", tonWebhook)
	webhooks.Post("/yoomoney", yoomoneyWebhook)
	webhooks.Post("/qiwi", qiwiWebhook)
	
	// Protected routes
	api.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	
	// Payment routes
	payments := api.Group("/payments")
	payments.Get("/methods", getPaymentMethods)
	payments.Post("/create", createPayment)
	payments.Get("/:id", getPayment)
	payments.Post("/:id/cancel", cancelPayment)
	payments.Post("/:id/refund", refundPayment)
	
	// User payment history
	payments.Get("/history", getPaymentHistory)
	
	// Admin routes
	admin := api.Group("/admin")
	admin.Use(middleware.AdminMiddleware())
	admin.Get("/payments", getAllPayments)
	admin.Get("/payments/stats", getPaymentStats)
	admin.Post("/payments/:id/refund", adminRefundPayment)
	
	// Health check
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"status": "ok",
			"service": "payment",
		})
	})
}

func getPaymentMethods(c *fiber.Ctx) error {
	methods := []PaymentMethod{
		{
			ID:          1,
			Provider:    StripeProvider,
			Name:        "Credit Card (Stripe)",
			Description: "Pay with Visa, MasterCard, American Express",
			IsActive:    true,
		},
		{
			ID:          2,
			Provider:    PayPalProvider,
			Name:        "PayPal",
			Description: "Pay with your PayPal account",
			IsActive:    true,
		},
		{
			ID:          3,
			Provider:    BinanceProvider,
			Name:        "Binance Pay",
			Description: "Pay with Binance Pay",
			IsActive:    true,
		},
		{
			ID:          4,
			Provider:    TONProvider,
			Name:        "TON Wallet",
			Description: "Pay with TON cryptocurrency",
			IsActive:    true,
		},
		{
			ID:          5,
			Provider:    YooMoneyProvider,
			Name:        "YooMoney",
			Description: "Pay with YooMoney wallet",
			IsActive:    true,
		},
		{
			ID:          6,
			Provider:    QiwiProvider,
			Name:        "QIWI",
			Description: "Pay with QIWI wallet",
			IsActive:    true,
		},
		{
			ID:          7,
			Provider:    InternalProvider,
			Name:        "Internal Balance",
			Description: "Pay with internal account balance",
			IsActive:    true,
		},
	}
	
	return c.JSON(fiber.Map{
		"payment_methods": methods,
	})
}

func createPayment(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	
	var req struct {
		OrderID       uint           `json:"order_id" validate:"required"`
		Provider      PaymentProvider `json:"provider" validate:"required"`
		Amount        float64        `json:"amount" validate:"required"`
		Currency      string         `json:"currency"`
		CallbackURL   string         `json:"callback_url"`
		ReturnURL     string         `json:"return_url"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	if req.Currency == "" {
		req.Currency = "USD"
	}
	
	// Verify order belongs to user
	var order models.Order
	if err := database.DB.Where("id = ? AND user_id = ?", req.OrderID, userID).First(&order).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Order not found",
		})
	}
	
	// Check if payment already exists
	var existingPayment PaymentTransaction
	if err := database.DB.Where("order_id = ? AND status IN ?", req.OrderID, 
		[]PaymentStatus{PaymentPending, PaymentProcessing}).First(&existingPayment).Error; err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error": "Payment already exists for this order",
		})
	}
	
	// Generate transaction ID
	transactionID := generateTransactionID()
	
	// Create payment transaction
	payment := PaymentTransaction{
		OrderID:       req.OrderID,
		UserID:        userID,
		Provider:      req.Provider,
		Amount:        req.Amount,
		Currency:      req.Currency,
		Status:        PaymentPending,
		TransactionID: transactionID,
		CallbackURL:   req.CallbackURL,
		WebhookURL:    fmt.Sprintf("%s/api/v1/webhooks/%s", cfg.PaymentServiceURL, req.Provider),
	}
	
	// Create payment based on provider
	var paymentURL string
	var err error
	
	switch req.Provider {
	case StripeProvider:
		paymentURL, err = createStripePayment(payment, req.ReturnURL)
	case PayPalProvider:
		paymentURL, err = createPayPalPayment(payment, req.ReturnURL)
	case BinanceProvider:
		paymentURL, err = createBinancePayment(payment, req.ReturnURL)
	case TONProvider:
		paymentURL, err = createTONPayment(payment, req.ReturnURL)
	case YooMoneyProvider:
		paymentURL, err = createYooMoneyPayment(payment, req.ReturnURL)
	case QiwiProvider:
		paymentURL, err = createQiwiPayment(payment, req.ReturnURL)
	case InternalProvider:
		paymentURL, err = createInternalPayment(payment)
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Unsupported payment provider",
		})
	}
	
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to create payment: %v", err),
		})
	}
	
	payment.PaymentURL = paymentURL
	payment.Status = PaymentProcessing
	
	if err := database.DB.Create(&payment).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to save payment",
		})
	}
	
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"message": "Payment created successfully",
		"payment": fiber.Map{
			"id":             payment.ID,
			"transaction_id": payment.TransactionID,
			"amount":         payment.Amount,
			"currency":       payment.Currency,
			"provider":       payment.Provider,
			"status":         payment.Status,
			"payment_url":    payment.PaymentURL,
			"created_at":     payment.CreatedAt,
		},
	})
}

func getPayment(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	paymentID := c.Params("id")
	
	var payment PaymentTransaction
	if err := database.DB.Where("id = ? AND user_id = ?", paymentID, userID).First(&payment).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Payment not found",
		})
	}
	
	return c.JSON(fiber.Map{
		"payment": payment,
	})
}

func cancelPayment(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	paymentID := c.Params("id")
	
	var payment PaymentTransaction
	if err := database.DB.Where("id = ? AND user_id = ?", paymentID, userID).First(&payment).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Payment not found",
		})
	}
	
	if payment.Status != PaymentPending && payment.Status != PaymentProcessing {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Cannot cancel payment in current status",
		})
	}
	
	// Cancel payment with provider
	err := cancelPaymentWithProvider(payment)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to cancel payment: %v", err),
		})
	}
	
	payment.Status = PaymentCancelled
	if err := database.DB.Save(&payment).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update payment status",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Payment cancelled successfully",
	})
}

func refundPayment(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	paymentID := c.Params("id")
	
	var req struct {
		Amount   *float64 `json:"amount"`
		Reason   string   `json:"reason"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var payment PaymentTransaction
	if err := database.DB.Where("id = ? AND user_id = ?", paymentID, userID).First(&payment).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Payment not found",
		})
	}
	
	if payment.Status != PaymentCompleted {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Can only refund completed payments",
		})
	}
	
	refundAmount := payment.Amount
	if req.Amount != nil {
		refundAmount = *req.Amount
	}
	
	// Process refund with provider
	err := processRefundWithProvider(payment, refundAmount, req.Reason)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to process refund: %v", err),
		})
	}
	
	payment.Status = PaymentRefunded
	if err := database.DB.Save(&payment).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update payment status",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Refund processed successfully",
		"refund_amount": refundAmount,
	})
}

func getPaymentHistory(c *fiber.Ctx) error {
	userID := c.Locals("user_id").(uint)
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	
	offset := (page - 1) * limit
	
	var payments []PaymentTransaction
	var total int64
	
	database.DB.Model(&PaymentTransaction{}).Where("user_id = ?", userID).Count(&total)
	
	if err := database.DB.Where("user_id = ?", userID).
		Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&payments).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch payment history",
		})
	}
	
	return c.JSON(fiber.Map{
		"payments": payments,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getAllPayments(c *fiber.Ctx) error {
	page, _ := strconv.Atoi(c.Query("page", "1"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	status := c.Query("status")
	provider := c.Query("provider")
	
	offset := (page - 1) * limit
	
	query := database.DB.Model(&PaymentTransaction{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if provider != "" {
		query = query.Where("provider = ?", provider)
	}
	
	var payments []PaymentTransaction
	var total int64
	
	query.Count(&total)
	
	if err := query.Order("created_at DESC").
		Offset(offset).Limit(limit).Find(&payments).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to fetch payments",
		})
	}
	
	return c.JSON(fiber.Map{
		"payments": payments,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": (total + int64(limit) - 1) / int64(limit),
		},
	})
}

func getPaymentStats(c *fiber.Ctx) error {
	var stats struct {
		TotalPayments     int64   `json:"total_payments"`
		CompletedPayments int64   `json:"completed_payments"`
		FailedPayments    int64   `json:"failed_payments"`
		RefundedPayments  int64   `json:"refunded_payments"`
		TotalRevenue      float64 `json:"total_revenue"`
		TodayRevenue      float64 `json:"today_revenue"`
		ProviderStats     map[string]int64 `json:"provider_stats"`
	}
	
	// Count payments by status
	database.DB.Model(&PaymentTransaction{}).Count(&stats.TotalPayments)
	database.DB.Model(&PaymentTransaction{}).Where("status = ?", PaymentCompleted).Count(&stats.CompletedPayments)
	database.DB.Model(&PaymentTransaction{}).Where("status = ?", PaymentFailed).Count(&stats.FailedPayments)
	database.DB.Model(&PaymentTransaction{}).Where("status = ?", PaymentRefunded).Count(&stats.RefundedPayments)
	
	// Calculate revenue
	database.DB.Model(&PaymentTransaction{}).Where("status = ?", PaymentCompleted).
		Select("COALESCE(SUM(amount), 0)").Scan(&stats.TotalRevenue)
	
	// Today's revenue
	today := time.Now().Format("2006-01-02")
	database.DB.Model(&PaymentTransaction{}).Where("status = ? AND DATE(created_at) = ?", 
		PaymentCompleted, today).
		Select("COALESCE(SUM(amount), 0)").Scan(&stats.TodayRevenue)
	
	// Provider stats
	stats.ProviderStats = make(map[string]int64)
	providers := []PaymentProvider{StripeProvider, PayPalProvider, BinanceProvider, TONProvider, YooMoneyProvider, QiwiProvider, InternalProvider}
	for _, provider := range providers {
		var count int64
		database.DB.Model(&PaymentTransaction{}).Where("provider = ?", provider).Count(&count)
		stats.ProviderStats[string(provider)] = count
	}
	
	return c.JSON(fiber.Map{
		"stats": stats,
	})
}

func adminRefundPayment(c *fiber.Ctx) error {
	paymentID := c.Params("id")
	
	var req struct {
		Amount float64 `json:"amount" validate:"required"`
		Reason string  `json:"reason"`
	}
	
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid request body",
		})
	}
	
	var payment PaymentTransaction
	if err := database.DB.First(&payment, paymentID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"error": "Payment not found",
		})
	}
	
	if payment.Status != PaymentCompleted {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Can only refund completed payments",
		})
	}
	
	// Process refund with provider
	err := processRefundWithProvider(payment, req.Amount, req.Reason)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to process refund: %v", err),
		})
	}
	
	payment.Status = PaymentRefunded
	if err := database.DB.Save(&payment).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Failed to update payment status",
		})
	}
	
	return c.JSON(fiber.Map{
		"message": "Refund processed successfully",
		"refund_amount": req.Amount,
	})
}

// Webhook handlers
func stripeWebhook(c *fiber.Ctx) error {
	// TODO: Implement Stripe webhook handler
	return c.JSON(fiber.Map{"status": "ok"})
}

func paypalWebhook(c *fiber.Ctx) error {
	// TODO: Implement PayPal webhook handler
	return c.JSON(fiber.Map{"status": "ok"})
}

func binanceWebhook(c *fiber.Ctx) error {
	// TODO: Implement Binance webhook handler
	return c.JSON(fiber.Map{"status": "ok"})
}

func tonWebhook(c *fiber.Ctx) error {
	// TODO: Implement TON webhook handler
	return c.JSON(fiber.Map{"status": "ok"})
}

func yoomoneyWebhook(c *fiber.Ctx) error {
	// TODO: Implement YooMoney webhook handler
	return c.JSON(fiber.Map{"status": "ok"})
}

func qiwiWebhook(c *fiber.Ctx) error {
	// TODO: Implement QIWI webhook handler
	return c.JSON(fiber.Map{"status": "ok"})
}

// Payment provider implementations
func createStripePayment(payment PaymentTransaction, returnURL string) (string, error) {
	// TODO: Implement Stripe payment creation
	return fmt.Sprintf("https://checkout.stripe.com/pay/%s", payment.TransactionID), nil
}

func createPayPalPayment(payment PaymentTransaction, returnURL string) (string, error) {
	// TODO: Implement PayPal payment creation
	return fmt.Sprintf("https://www.paypal.com/checkoutnow?token=%s", payment.TransactionID), nil
}

func createBinancePayment(payment PaymentTransaction, returnURL string) (string, error) {
	// TODO: Implement Binance payment creation
	return fmt.Sprintf("https://pay.binance.com/pay/%s", payment.TransactionID), nil
}

func createTONPayment(payment PaymentTransaction, returnURL string) (string, error) {
	// TODO: Implement TON payment creation
	return fmt.Sprintf("ton://transfer/%s", payment.TransactionID), nil
}

func createYooMoneyPayment(payment PaymentTransaction, returnURL string) (string, error) {
	// TODO: Implement YooMoney payment creation
	return fmt.Sprintf("https://yoomoney.ru/checkout/payments/v2/checkout/%s", payment.TransactionID), nil
}

func createQiwiPayment(payment PaymentTransaction, returnURL string) (string, error) {
	// TODO: Implement QIWI payment creation
	return fmt.Sprintf("https://qiwi.com/payment/form/%s", payment.TransactionID), nil
}

func createInternalPayment(payment PaymentTransaction) (string, error) {
	// TODO: Implement internal balance payment
	return "", nil
}

func cancelPaymentWithProvider(payment PaymentTransaction) error {
	// TODO: Implement payment cancellation for each provider
	return nil
}

func processRefundWithProvider(payment PaymentTransaction, amount float64, reason string) error {
	// TODO: Implement refund processing for each provider
	return nil
}

func generateTransactionID() string {
	return "TXN-" + uuid.New().String()[:12].ToUpper()
}

