# 🚀 TGMarket - Быстрый старт

## Что создано

✅ **Микросервисная архитектура на Go**
- Auth Service (8001) - Аутентификация и JWT
- User Service (8002) - Управление пользователями
- Product Service (8003) - Каталог товаров
- Cart Service (8004) - Корзина покупок

✅ **Общие библиотеки**
- Конфигурация и переменные окружения
- Подключение к PostgreSQL и Redis
- JWT middleware и аутентификация
- Общие модели данных

✅ **Docker контейнеризация**
- Dockerfile для каждого сервиса
- docker-compose.yml для всех сервисов
- Nginx для фронтенда с проксированием API

✅ **Инфраструктура**
- PostgreSQL с тестовыми данными
- Redis для кэширования
- Makefile для управления
- Скрипты тестирования API

## 🏃‍♂️ Запуск проекта

### Вариант 1: Docker (рекомендуется)
```bash
# Запуск всех сервисов
make docker-run

# Проверка статуса
docker-compose -f deployments/docker/docker-compose.yml ps
```

### Вариант 2: Локально
```bash
# Установка зависимостей
make install

# Запуск PostgreSQL и Redis (отдельно)
# Затем запуск всех сервисов
make run-all
```

## 🔍 Тестирование

```bash
# Тест API endpoints
./scripts/test-api.sh

# Проверка здоровья сервисов
make health
```

## 📡 API Endpoints

- **Auth**: http://localhost:8001/api/v1/auth/
- **User**: http://localhost:8002/api/v1/users/
- **Product**: http://localhost:8003/api/v1/products/
- **Cart**: http://localhost:8004/api/v1/cart/
- **Frontend**: http://localhost:3000

## 🗄️ База данных

- **PostgreSQL**: localhost:5432
- **Database**: tgmarket
- **User**: postgres / password
- **Redis**: localhost:6379

## 📝 Следующие шаги

1. **Order Service** - Создание и управление заказами
2. **Payment Service** - Интеграция с платежными системами
3. **Notification Service** - Email/SMS уведомления
4. **Admin Panel** - Панель администратора
5. **Analytics Service** - Аналитика и отчеты

## 🛠️ Разработка

```bash
# Добавление нового сервиса
mkdir services/new-service
# Создать main.go
# Добавить Dockerfile
# Обновить docker-compose.yml
```

---

**Готово к разработке!** 🎉

