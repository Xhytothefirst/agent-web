package route

import (
	"agent-web/server/global"
	"agent-web/server/model"
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/tmaxmax/go-sse"
	"gorm.io/gorm"
)

func RouteInternal() {
	internalGroup := global.Server.Group("/internal")
	internalGroup.POST("/agent-result", agentResult)
}

func agentResult(c *echo.Context) error {

	var codexTask model.CodexTask

	if err := c.Bind(&codexTask); err != nil {
		return c.JSON(http.StatusInternalServerError, "error")
	}

	modelOutput := codexTask.ModelOutput
	if modelOutput.TaskId == nil {
		return c.JSON(http.StatusOK, "缺少任务id")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	status := "start"
	task := model.Task{ID: *modelOutput.TaskId}
	if codexTask.IsFinished {
		err := global.Database.Transaction(func(tx *gorm.DB) error {

			err := tx.Model(&task).Updates(model.Task{Status: "finish", Result: &codexTask}).Error
			if err != nil {
				global.Server.Logger.Error("数据库错误", err)
				return errors.New("数据库错误")
			}

			err = tx.First(&task, model.Task{ID: *modelOutput.TaskId}).Error
			if err != nil {
				global.Server.Logger.Error("数据库错误", err)
				return errors.New("数据库错误")
			}
			return nil
		})
		status = "finish"
		if err != nil {
			return global.ErrorHandler(c, err, "")
		}

	}

	global.Rdb.Set(
		ctx,
		TaskInfoKey+strconv.FormatInt(task.ID, 10),
		model.CacheTask{Current: codexTask.WindowEnd, Total: codexTask.Total},
		0)

	message := &sse.Message{Type: sse.Type("task")}
	message.AppendData(model.SseResp{
		TaskId: *modelOutput.TaskId,
		Status: status,
		Progress: model.TaskProgress{
			Current: codexTask.WindowEnd,
			Total:   codexTask.Total,
		},
		UpdatedAt: &task.UpdatedAt,
	}.ToSseEvent())
	err := global.SseServer.Publish(message, global.SseTopic)
	if err != nil {
		return global.ErrorHandler(c, err, "发送事件错误")
	}

	global.Server.Logger.Info("任务更新")

	return c.NoContent(http.StatusOK)
}
