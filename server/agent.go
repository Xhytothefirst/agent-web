package main

import (
	pb "agent-web/server/pb/protos"
	"context"
	"log"
	"net/http"
	"time"
	"uuid"

	"github.com/labstack/echo/v5"
)

func callAgent(c *echo.Context) error {

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	taskId := uuid.New().String()
	workspace, err := initTaskWorkspace(taskId)
	if err != nil {
		log.Fatalf("任务目录创建失败: %v", err)
		return err
	}

	resp, err := agentClient.StartTask(ctx, &pb.AgentReq{TaskId: taskId, Workspace: *workspace})
	if err != nil {
		log.Fatalf("RPC 调用失败: %v", err)
		return err
	}

	return c.JSON(http.StatusOK, resp)
}

func RouteAgent() {
	server.GET("/agent", callAgent)
}
