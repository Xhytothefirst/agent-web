package global

import (
	"agent-web/server/model"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

var Server *echo.Echo

func InitEchoServer() {

	Server = echo.New()

	Server.Use(middleware.RequestLogger())
	Server.Use(middleware.Recover())

}

func ErrorHandler(c *echo.Context, err error, message string) error {
	Server.Logger.Error(message, err)
	return c.JSON(http.StatusInternalServerError, model.ApiResp{Code: http.StatusInternalServerError, Message: message})
}
