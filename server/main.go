package main

import (
	"agent-web/server/global"
	"agent-web/server/route"
	"agent-web/server/service"
	"context"
	"net/http"

	"github.com/labstack/echo/v5"
)

func main() {

	config := echo.StartConfig{
		Address: ":1323",
		BeforeServeFunc: func(s *http.Server) error {
			s.WriteTimeout = 0
			return nil
		},
	}

	global.LoadConfig()
	global.InitRedis()
	global.InitDatabase()
	global.InitRpcClient()
	global.InitEchoServer()
	global.InitSseServer()
	route.RouteAgent()
	route.RouteTask()
	route.RouteInternal()

	service.InitWorkspace()

	if err := config.Start(context.Background(), global.Server); err != nil {
		global.Server.Logger.Error("failed to start server", "error", err)
	}
}
