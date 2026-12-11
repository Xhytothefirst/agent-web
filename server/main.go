package main

import (
	"agent-web/server/global"
	"agent-web/server/route"
	"context"
	"net/http"

	"github.com/labstack/echo/v5"
)

func main() {
	//ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	//defer stop()
	config := echo.StartConfig{
		Address: ":1323",
		BeforeServeFunc: func(s *http.Server) error {
			s.WriteTimeout = 0
			return nil
		},
	}

	global.InitDataDir()
	global.InitWorkspace()
	logClose := global.InitEchoServer()
	defer logClose()

	global.LoadConfig()
	global.InitCache()
	global.InitDatabase()
	global.InitRpcClient()
	global.InitSseServer()
	global.InitStripedMutex()
	route.RouteAgent()
	route.RouteTask()
	route.RouteInternal()

	// 静态托管必须在 API 路由之后注册（见 InitStaticWeb 注释）
	global.InitStaticWeb()

	if err := config.Start(context.Background(), global.Server); err != nil {
		global.Server.Logger.Error("failed to start server", "error", err)
	}
}
