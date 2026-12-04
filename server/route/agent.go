package route

import (
	"agent-web/server/global"
	"agent-web/server/model"
	pb "agent-web/server/pb/protos"
	"agent-web/server/service"
	"context"
	"log"
	"net/http"
	"time"
	"uuid"

	"github.com/labstack/echo/v5"
	"github.com/tmaxmax/go-sse"
)

func callAgent(c *echo.Context) error {

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	uuid := uuid.New().String()
	workspace, err := service.InitTaskWorkspace(uuid)
	if err != nil {
		log.Fatalf("任务目录创建失败: %v", err)
		return err
	}

	taskId, err := SaveTask(uuid, 50)
	if err != nil {
		log.Fatalf("任务创建失败: %v", err)
		return err
	}
	resp, err := global.AgentClient.StartTask(ctx, &pb.AgentReq{
		TaskId:    *taskId,
		Workspace: *workspace,
	})
	if err != nil {
		log.Fatalf("RPC 调用失败: %v", err)
		return err
	}

	message:=&sse.Message{Type: sse.Type("task")}
	message.AppendData(model.SseResp{TaskId: *taskId, Status: "start"}.ToSseEvent())
	global.SseServer.Publish(message, global.SseTopic)
	return c.JSON(http.StatusOK, model.SuccessApiResp(resp))
}

func RouteAgent() {
	global.Server.GET("/agent", callAgent)
}
