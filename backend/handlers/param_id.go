package handlers

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
)

// paramID membaca parameter ID dari URL; ok=false kalau bukan angka positif.
// Jangan teruskan string mentah ke First(&x, id): GORM memakainya sebagai potongan SQL.
func paramID(c *fiber.Ctx, name string) (id uint, ok bool) {
	n, err := strconv.ParseUint(c.Params(name), 10, 32)
	return uint(n), err == nil && n != 0
}
