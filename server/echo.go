package main

import (
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

var server *echo.Echo

func InitEchoServer() {
	server = echo.New()

	server.Use(middleware.RequestLogger())
	server.Use(middleware.Recover())

	server.GET("/", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"message": "Hello, World!"})
	})
	RouteAgent()

	if err := server.Start(":1323"); err != nil {
		server.Logger.Error("failed to start server", "error", err)
	}
}
