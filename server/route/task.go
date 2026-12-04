package route

import (
	"agent-web/server/global"
	"agent-web/server/model"
	"log"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/tmaxmax/go-sse"
)

func RouteTask() {
	taskGroup := global.Server.Group("/task")
	taskGroup.GET("/info/:id", info)
	taskGroup.GET("/search", search)
	taskGroup.GET("/sse/event", func(c *echo.Context) error {
		message := &sse.Message{Type: sse.Type("task")}
		message.AppendData(model.SseResp{TaskId: 1, Status: "start"}.ToSseEvent())
		global.SseServer.Publish(message, global.SseTopic)
		return c.JSON(http.StatusOK,model.SuccessApiResp("test"))
	})
	taskGroup.GET("/sse", echo.WrapHandler(global.SseServer))
}

func info(c *echo.Context) error {

	taskId, err := echo.PathParam[int64](c, "id")
	if err != nil {
		log.Fatalf("参数错误:%v", err)
		return c.JSON(http.StatusOK, "缺少id")
	}

	var task model.Task
	global.Database.First(&task, model.Task{ID: taskId})
	return c.JSON(http.StatusOK, model.SuccessApiResp(task))
}

func search(c *echo.Context) error {

	var tasks []model.Task
	global.Database.Find(&tasks, model.Task{})
	return c.JSON(http.StatusOK, model.SuccessApiResp(tasks))
}

func SaveTask(uuid string, quantity uint) (*int64, error) {

	task := model.Task{
		Uuid:         uuid,
		Name:         time.Now().String() + "_task",
		DataQuantity: quantity,
		Status:       "start",
	}

	result := global.Database.Save(&task)
	if result.Error != nil {
		return nil, result.Error
	}

	return &task.ID, nil

}
