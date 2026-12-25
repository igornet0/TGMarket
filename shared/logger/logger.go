package logger

import (
	"log"
	"os"
	"time"

	"github.com/gofiber/fiber/v2"
)

func SetupLogger() *log.Logger {
	return log.New(os.Stdout, "", log.LstdFlags|log.Lshortfile)
}

func RequestLogger() fiber.Handler {
	return func(c *fiber.Ctx) error {
		start := time.Now()
		
		err := c.Next()
		
		duration := time.Since(start)
		
		log.Printf("[%s] %s %s - %d - %v",
			c.Method(),
			c.Path(),
			c.IP(),
			c.Response().StatusCode(),
			duration,
		)
		
		return err
	}
}

