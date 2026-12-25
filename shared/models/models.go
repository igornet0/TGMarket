package models

import (
	"time"

	"gorm.io/gorm"
)

// Base model with common fields
type BaseModel struct {
	ID        uint           `json:"id" gorm:"primarykey"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

// User model
type User struct {
	BaseModel
	Email     string `json:"email" gorm:"uniqueIndex;not null"`
	Username  string `json:"username" gorm:"uniqueIndex;not null"`
	Password  string `json:"-" gorm:"not null"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Phone     string `json:"phone"`
	Role      string `json:"role" gorm:"default:'user'"`
	IsActive  bool   `json:"is_active" gorm:"default:true"`
	
	// Relations
	Addresses []Address `json:"addresses,omitempty" gorm:"foreignKey:UserID"`
	Orders    []Order   `json:"orders,omitempty" gorm:"foreignKey:UserID"`
}

// Address model
type Address struct {
	BaseModel
	UserID      uint   `json:"user_id" gorm:"not null"`
	Title       string `json:"title"`
	Country     string `json:"country"`
	City        string `json:"city"`
	Street      string `json:"street"`
	HouseNumber string `json:"house_number"`
	Apartment   string `json:"apartment"`
	PostalCode  string `json:"postal_code"`
	IsDefault   bool   `json:"is_default" gorm:"default:false"`
	
	// Relations
	User User `json:"user,omitempty" gorm:"foreignKey:UserID"`
}

// Category model
type Category struct {
	BaseModel
	Name        string `json:"name" gorm:"not null"`
	Slug        string `json:"slug" gorm:"uniqueIndex;not null"`
	Description string `json:"description"`
	ImageURL    string `json:"image_url"`
	ParentID    *uint  `json:"parent_id"`
	IsActive    bool   `json:"is_active" gorm:"default:true"`
	SortOrder   int    `json:"sort_order" gorm:"default:0"`
	
	// Relations
	Parent   *Category  `json:"parent,omitempty" gorm:"foreignKey:ParentID"`
	Children []Category `json:"children,omitempty" gorm:"foreignKey:ParentID"`
	Products []Product  `json:"products,omitempty" gorm:"foreignKey:CategoryID"`
}

// Product model
type Product struct {
	BaseModel
	Name        string  `json:"name" gorm:"not null"`
	Slug        string  `json:"slug" gorm:"uniqueIndex;not null"`
	Description string  `json:"description"`
	SKU         string  `json:"sku" gorm:"uniqueIndex;not null"`
	Price       float64 `json:"price" gorm:"not null"`
	ComparePrice *float64 `json:"compare_price"`
	CostPrice   *float64 `json:"cost_price"`
	Weight      float64 `json:"weight"`
	Dimensions  string  `json:"dimensions"` // JSON string for width, height, depth
	CategoryID  uint    `json:"category_id" gorm:"not null"`
	IsActive    bool    `json:"is_active" gorm:"default:true"`
	IsDigital   bool    `json:"is_digital" gorm:"default:false"`
	Tags        string  `json:"tags"` // Comma-separated tags
	
	// Relations
	Category     Category      `json:"category,omitempty" gorm:"foreignKey:CategoryID"`
	Images       []ProductImage `json:"images,omitempty" gorm:"foreignKey:ProductID"`
	Variants     []ProductVariant `json:"variants,omitempty" gorm:"foreignKey:ProductID"`
	Inventory    []Inventory   `json:"inventory,omitempty" gorm:"foreignKey:ProductID"`
	CartItems    []CartItem    `json:"cart_items,omitempty" gorm:"foreignKey:ProductID"`
	OrderItems   []OrderItem   `json:"order_items,omitempty" gorm:"foreignKey:ProductID"`
}

// ProductImage model
type ProductImage struct {
	BaseModel
	ProductID uint   `json:"product_id" gorm:"not null"`
	URL       string `json:"url" gorm:"not null"`
	Alt       string `json:"alt"`
	SortOrder int    `json:"sort_order" gorm:"default:0"`
	
	// Relations
	Product Product `json:"product,omitempty" gorm:"foreignKey:ProductID"`
}

// ProductVariant model (for different sizes, colors, etc.)
type ProductVariant struct {
	BaseModel
	ProductID uint    `json:"product_id" gorm:"not null"`
	Name      string  `json:"name" gorm:"not null"`
	SKU       string  `json:"sku" gorm:"uniqueIndex;not null"`
	Price     float64 `json:"price"`
	Weight    float64 `json:"weight"`
	IsActive  bool    `json:"is_active" gorm:"default:true"`
	
	// Relations
	Product Product `json:"product,omitempty" gorm:"foreignKey:ProductID"`
}

// Inventory model
type Inventory struct {
	BaseModel
	ProductID     uint   `json:"product_id" gorm:"not null"`
	VariantID     *uint  `json:"variant_id"`
	WarehouseID   uint   `json:"warehouse_id" gorm:"not null"`
	Quantity      int    `json:"quantity" gorm:"not null"`
	ReservedQty   int    `json:"reserved_qty" gorm:"default:0"`
	Location      string `json:"location"`
	
	// Relations
	Product   Product   `json:"product,omitempty" gorm:"foreignKey:ProductID"`
	Variant   *ProductVariant `json:"variant,omitempty" gorm:"foreignKey:VariantID"`
	Warehouse Warehouse `json:"warehouse,omitempty" gorm:"foreignKey:WarehouseID"`
}

// Warehouse model
type Warehouse struct {
	BaseModel
	Name        string `json:"name" gorm:"not null"`
	Address     string `json:"address"`
	City        string `json:"city"`
	Country     string `json:"country"`
	IsActive    bool   `json:"is_active" gorm:"default:true"`
	
	// Relations
	Inventory []Inventory `json:"inventory,omitempty" gorm:"foreignKey:WarehouseID"`
}

// Cart model
type Cart struct {
	BaseModel
	UserID    uint       `json:"user_id" gorm:"not null"`
	SessionID string     `json:"session_id"`
	Items     []CartItem `json:"items,omitempty" gorm:"foreignKey:CartID"`
	
	// Relations
	User User `json:"user,omitempty" gorm:"foreignKey:UserID"`
}

// CartItem model
type CartItem struct {
	BaseModel
	CartID    uint    `json:"cart_id" gorm:"not null"`
	ProductID uint    `json:"product_id" gorm:"not null"`
	VariantID *uint   `json:"variant_id"`
	Quantity  int     `json:"quantity" gorm:"not null"`
	Price     float64 `json:"price" gorm:"not null"`
	
	// Relations
	Cart    Cart            `json:"cart,omitempty" gorm:"foreignKey:CartID"`
	Product Product         `json:"product,omitempty" gorm:"foreignKey:ProductID"`
	Variant *ProductVariant `json:"variant,omitempty" gorm:"foreignKey:VariantID"`
}

// Order model
type Order struct {
	BaseModel
	UserID        uint        `json:"user_id" gorm:"not null"`
	OrderNumber   string      `json:"order_number" gorm:"uniqueIndex;not null"`
	Status        string      `json:"status" gorm:"default:'pending'"`
	PaymentStatus string      `json:"payment_status" gorm:"default:'pending'"`
	ShippingStatus string     `json:"shipping_status" gorm:"default:'pending'"`
	
	// Pricing
	Subtotal      float64 `json:"subtotal" gorm:"not null"`
	TaxAmount     float64 `json:"tax_amount" gorm:"default:0"`
	ShippingCost  float64 `json:"shipping_cost" gorm:"default:0"`
	DiscountAmount float64 `json:"discount_amount" gorm:"default:0"`
	TotalAmount   float64 `json:"total_amount" gorm:"not null"`
	
	// Customer info
	CustomerEmail string `json:"customer_email"`
	CustomerPhone string `json:"customer_phone"`
	
	// Shipping address
	ShippingAddress string `json:"shipping_address"`
	
	// Payment info
	PaymentMethod string `json:"payment_method"`
	PaymentID     string `json:"payment_id"`
	
	// Shipping info
	TrackingNumber string `json:"tracking_number"`
	ShippingMethod string `json:"shipping_method"`
	
	// Relations
	User  User       `json:"user,omitempty" gorm:"foreignKey:UserID"`
	Items []OrderItem `json:"items,omitempty" gorm:"foreignKey:OrderID"`
}

// OrderItem model
type OrderItem struct {
	BaseModel
	OrderID   uint    `json:"order_id" gorm:"not null"`
	ProductID uint    `json:"product_id" gorm:"not null"`
	VariantID *uint   `json:"variant_id"`
	Quantity  int     `json:"quantity" gorm:"not null"`
	Price     float64 `json:"price" gorm:"not null"`
	
	// Relations
	Order   Order           `json:"order,omitempty" gorm:"foreignKey:OrderID"`
	Product Product         `json:"product,omitempty" gorm:"foreignKey:ProductID"`
	Variant *ProductVariant `json:"variant,omitempty" gorm:"foreignKey:VariantID"`
}

// InventoryMovement model
type InventoryMovement struct {
	BaseModel
	ProductID   uint    `json:"product_id" gorm:"not null"`
	VariantID   *uint   `json:"variant_id"`
	WarehouseID uint    `json:"warehouse_id" gorm:"not null"`
	Quantity    int     `json:"quantity" gorm:"not null"`
	Type        string  `json:"type" gorm:"not null"` // adjustment, stock_in, stock_out, transfer_in, transfer_out, bulk_update
	Reason      string  `json:"reason"`
	NewQuantity int     `json:"new_quantity" gorm:"not null"`
	
	// Relations
	Product   Product         `json:"product,omitempty" gorm:"foreignKey:ProductID"`
	Variant   *ProductVariant `json:"variant,omitempty" gorm:"foreignKey:VariantID"`
	Warehouse Warehouse       `json:"warehouse,omitempty" gorm:"foreignKey:WarehouseID"`
}
