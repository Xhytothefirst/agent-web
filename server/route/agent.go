package route

import (
	"agent-web/server/global"
	"agent-web/server/model"
	pb "agent-web/server/pb/protos"
	"agent-web/server/service"
	"context"
	"log"
	"time"

	"github.com/labstack/echo/v5"
)

func callAgent(c *echo.Context) error {

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	uuid, workspace, err := service.InitTaskWorkspace()
	if err != nil {
		log.Fatalf("任务目录创建失败: %v", err)
		return err
	}

	taskId, err := SaveTask(*uuid, 50)
	if err != nil {
		log.Fatalf("任务创建失败: %v", err)
		return err
	}
	resp, err := global.AgentClient.StartTask(ctx, &pb.AgentReq{
		TaskId:    *taskId,
		Workspace: *workspace,
		Model:     global.Config.Model,
	})
	if err != nil {
		log.Fatalf("RPC 调用失败: %v", err)
		return err
	}

	return model.SuccessApiResp(c, resp)
}

func RouteAgent() {
	global.Server.GET("/agent", callAgent)
}
