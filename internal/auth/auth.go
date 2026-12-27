// Package auth is a deliberately small bearer-token gate in front of the API.
package auth

import (
	"crypto/subtle"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// RequireAPIKey rejects requests that do not carry one of the configured
// tokens in an Authorization: Bearer header.
//
// The comparison is constant time per token so a caller cannot learn a key by
// timing the responses.
func RequireAPIKey(keys []string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		const prefix = "Bearer "
		header := c.Get(fiber.HeaderAuthorization)
		if !strings.HasPrefix(header, prefix) {
			return unauthorized(c)
		}
		provided := strings.TrimSpace(strings.TrimPrefix(header, prefix))
		if provided == "" {
			return unauthorized(c)
		}
		for _, key := range keys {
			if subtle.ConstantTimeCompare([]byte(provided), []byte(key)) == 1 {
				return c.Next()
			}
		}
		return unauthorized(c)
	}
}

func unauthorized(c *fiber.Ctx) error {
	c.Set(fiber.HeaderWWWAuthenticate, `Bearer realm="money-transfer"`)
	return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
		"error": fiber.Map{"code": "unauthorized", "message": "missing or invalid API key"},
	})
}
