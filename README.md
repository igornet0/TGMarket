# TGMarket - E-commerce Microservices Platform

🚀 **TGMarket** - это современная платформа электронной коммерции, построенная на микросервисной архитектуре с использованием Go и React.

## 🏗️ Архитектура

### Микросервисы
- **Auth Service** (8001) - Аутентификация и авторизация
- **User Service** (8002) - Управление пользователями и профилями
- **Product Service** (8003) - Каталог товаров и категории
- **Cart Service** (8004) - Корзина покупок
- **Order Service** (8005) - Управление заказами
- **Payment Service** (8006) - Платежные системы
- **Inventory Service** (8007) - Учет складов и остатков
- **Delivery Service** (8008) - Логистика и доставка
- **Notification Service** (8009) - Уведомления
- **Search Service** (8010) - Поиск товаров
- **Analytics Service** (8011) - Аналитика и отчеты
- **Admin Service** (8012) - Панель администратора

### Технологический стек
- **Backend**: Go (Golang) + Fiber
- **Frontend**: React + Vite
- **Database**: PostgreSQL + Redis
- **Search**: ElasticSearch / MeiliSearch
- **Message Queue**: Kafka / NATS
- **Containerization**: Docker + Kubernetes
- **Monitoring**: Prometheus + Grafana

## 🚀 Быстрый старт

### Предварительные требования
- Go 1.21+
- Node.js 18+
- PostgreSQL 15+
- Redis 7+
- Docker & Docker Compose

### Установка и запуск

1. **Клонирование репозитория**
```bash
git clone <repository-url>
cd TGMarket
```

2. **Настройка окружения**
```bash
# Создайте .env файл
cp .env.example .env

# Установите зависимости
make install
```

3. **Запуск с Docker (рекомендуется)**
```bash
# Запуск всех сервисов
make docker-run

# Проверка статуса
docker-compose -f deployments/docker/docker-compose.yml ps
```

4. **Или запуск локально**
```bash
# Убедитесь, что PostgreSQL и Redis запущены
# Затем запустите все сервисы
make run-all
```

### Доступные команды

```bash
# Разработка
make run-auth        # Запуск Auth Service
make run-user        # Запуск User Service
make run-product     # Запуск Product Service
make run-cart        # Запуск Cart Service
make run-all         # Запуск всех сервисов

# Docker
make docker-build    # Сборка Docker образов
make docker-run      # Запуск с Docker Compose
make docker-stop     # Остановка контейнеров
make docker-clean    # Очистка Docker ресурсов

# База данных
make db-reset        # Сброс БД с тестовыми данными

# Утилиты
make test            # Запуск тестов
make lint            # Проверка кода
make clean           # Очистка артефактов
make health          # Проверка здоровья сервисов
```

## 📡 API Endpoints

### Auth Service (8001)
```
POST /api/v1/auth/register     # Регистрация
POST /api/v1/auth/login        # Вход
POST /api/v1/auth/refresh      # Обновление токена
POST /api/v1/auth/logout       # Выход
GET  /api/v1/auth/me          # Текущий пользователь
```

### User Service (8002)
```
GET    /api/v1/users/me                    # Профиль пользователя
PUT    /api/v1/users/me                    # Обновление профиля
DELETE /api/v1/users/me                    # Удаление аккаунта
GET    /api/v1/addresses/                  # Список адресов
POST   /api/v1/addresses/                  # Добавление адреса
PUT    /api/v1/addresses/:id               # Обновление адреса
DELETE /api/v1/addresses/:id               # Удаление адреса
```

### Product Service (8003)
```
GET  /api/v1/categories           # Список категорий
GET  /api/v1/categories/:id       # Категория по ID
GET  /api/v1/products             # Список товаров
GET  /api/v1/products/:id         # Товар по ID
GET  /api/v1/products/search      # Поиск товаров
```

### Cart Service (8004)
```
GET    /api/v1/cart/              # Содержимое корзины
POST   /api/v1/cart/items         # Добавление в корзину
PUT    /api/v1/cart/items/:id     # Обновление количества
DELETE /api/v1/cart/items/:id     # Удаление из корзины
DELETE /api/v1/cart/              # Очистка корзины
```

## 🗄️ Структура базы данных

### Основные таблицы
- `users` - Пользователи
- `addresses` - Адреса пользователей
- `categories` - Категории товаров
- `products` - Товары
- `product_images` - Изображения товаров
- `product_variants` - Варианты товаров
- `warehouses` - Склады
- `inventory` - Остатки на складах
- `carts` - Корзины
- `cart_items` - Элементы корзины
- `orders` - Заказы
- `order_items` - Элементы заказов

## 🔧 Конфигурация

### Переменные окружения
```bash
# База данных
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=password
DB_NAME=tgmarket

# Redis
REDIS_HOST=localhost
REDIS_PORT=6379

# JWT
JWT_SECRET=your-secret-key
JWT_EXPIRATION=3600

# Сервисы
AUTH_SERVICE_URL=http://localhost:8001
USER_SERVICE_URL=http://localhost:8002
# ... и т.д.
```

## 🧪 Тестирование

```bash
# Запуск всех тестов
make test

# Запуск тестов конкретного сервиса
cd services/auth && go test ./...

# Проверка покрытия
go test -cover ./...
```

## 📊 Мониторинг

### Health Checks
```bash
# Проверка здоровья всех сервисов
make health

# Или вручную
curl http://localhost:8001/health
curl http://localhost:8002/health
curl http://localhost:8003/health
curl http://localhost:8004/health
```

## 🚀 Деплой в продакшн

### Kubernetes
```bash
# Применение манифестов
kubectl apply -f deployments/kubernetes/

# Проверка статуса
kubectl get pods
kubectl get services
```

### Docker Swarm
```bash
# Инициализация Swarm
docker swarm init

# Деплой стека
docker stack deploy -c docker-stack.yml tgmarket
```

## 🤝 Разработка

### Структура проекта
```
TGMarket/
├── services/           # Микросервисы
│   ├── auth/          # Auth Service
│   ├── user/          # User Service
│   ├── product/       # Product Service
│   └── cart/          # Cart Service
├── shared/            # Общие библиотеки
│   ├── config/        # Конфигурация
│   ├── database/      # Подключение к БД
│   ├── middleware/    # Middleware
│   └── models/        # Модели данных
├── deployments/       # Деплой конфигурации
│   ├── docker/        # Docker файлы
│   └── kubernetes/    # K8s манифесты
├── front_tgmrket/     # React фронтенд
└── scripts/           # Скрипты
```

### Добавление нового сервиса
1. Создайте директорию в `services/`
2. Добавьте Dockerfile в `deployments/docker/`
3. Обновите `docker-compose.yml`
4. Добавьте маршруты в Gateway

## 📝 Лицензия

MIT License - см. файл [LICENSE](LICENSE)

## 🆘 Поддержка

- 📧 Email: support@tgmarket.com
- 💬 Telegram: @tgmarket_support
- 🐛 Issues: [GitHub Issues](https://github.com/your-org/tgmarket/issues)

---

**TGMarket** - Современная платформа электронной коммерции для масштабируемых проектов 🚀

