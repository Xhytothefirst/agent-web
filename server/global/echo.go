package global

import (
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

var Server *echo.Echo

func InitEchoServer() {

	Server = echo.New()

	Server.Use(middleware.RequestLogger())
	Server.Use(middleware.Recover())

}
