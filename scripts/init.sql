-- Initialize TGMarket database
-- This script creates the initial database structure and sample data

-- Create extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- Create sample categories
INSERT INTO categories (id, name, slug, description, is_active, sort_order, created_at, updated_at) VALUES
(1, 'Electronics', 'electronics', 'Electronic devices and gadgets', true, 1, NOW(), NOW()),
(2, 'Clothing', 'clothing', 'Fashion and apparel', true, 2, NOW(), NOW()),
(3, 'Books', 'books', 'Books and literature', true, 3, NOW(), NOW()),
(4, 'Home & Garden', 'home-garden', 'Home improvement and gardening', true, 4, NOW(), NOW()),
(5, 'Sports', 'sports', 'Sports and outdoor equipment', true, 5, NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

-- Create sample products
INSERT INTO products (id, name, slug, description, sku, price, category_id, is_active, is_digital, tags, created_at, updated_at) VALUES
(1, 'iPhone 15 Pro', 'iphone-15-pro', 'Latest iPhone with advanced camera system', 'IPH15PRO-001', 999.99, 1, true, false, 'smartphone,apple,premium', NOW(), NOW()),
(2, 'MacBook Air M2', 'macbook-air-m2', 'Ultra-thin laptop with M2 chip', 'MBA-M2-001', 1299.99, 1, true, false, 'laptop,apple,m2', NOW(), NOW()),
(3, 'Nike Air Max', 'nike-air-max', 'Comfortable running shoes', 'NAM-001', 129.99, 2, true, false, 'shoes,nike,running', NOW(), NOW()),
(4, 'The Great Gatsby', 'great-gatsby', 'Classic American novel', 'TGG-001', 12.99, 3, true, true, 'book,classic,literature', NOW(), NOW()),
(5, 'Garden Tools Set', 'garden-tools-set', 'Complete set of gardening tools', 'GTS-001', 89.99, 4, true, false, 'garden,tools,outdoor', NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

-- Create sample warehouses
INSERT INTO warehouses (id, name, address, city, country, is_active, created_at, updated_at) VALUES
(1, 'Main Warehouse', '123 Industrial St', 'New York', 'USA', true, NOW(), NOW()),
(2, 'West Coast Warehouse', '456 Commerce Ave', 'Los Angeles', 'USA', true, NOW(), NOW()),
(3, 'European Warehouse', '789 Business Blvd', 'London', 'UK', true, NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

-- Create sample inventory
INSERT INTO inventory (id, product_id, warehouse_id, quantity, reserved_qty, location, created_at, updated_at) VALUES
(1, 1, 1, 50, 0, 'A1-B2-C3', NOW(), NOW()),
(2, 1, 2, 30, 0, 'A2-B1-C1', NOW(), NOW()),
(3, 2, 1, 25, 0, 'B1-C2-D3', NOW(), NOW()),
(4, 2, 3, 15, 0, 'B2-C1-D1', NOW(), NOW()),
(5, 3, 1, 100, 0, 'C1-D2-E3', NOW(), NOW()),
(6, 3, 2, 75, 0, 'C2-D1-E1', NOW(), NOW()),
(7, 4, 1, 200, 0, 'D1-E2-F3', NOW(), NOW()),
(8, 5, 1, 40, 0, 'E1-F2-G3', NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

-- Create admin user
INSERT INTO users (id, email, username, password, first_name, last_name, role, is_active, created_at, updated_at) VALUES
(1, 'admin@tgmarket.com', 'admin', 'admin123', 'Admin', 'User', 'admin', true, NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

-- Create sample user
INSERT INTO users (id, email, username, password, first_name, last_name, role, is_active, created_at, updated_at) VALUES
(2, 'user@example.com', 'testuser', 'user123', 'Test', 'User', 'user', true, NOW(), NOW())
ON CONFLICT (id) DO NOTHING;

