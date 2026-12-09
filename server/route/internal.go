package route

import (
	"agent-web/server/global"
	"agent-web/server/model"
	"agent-web/server/service"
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
	internalGroup.POST("/device-release", deviceRelease)
}

// deviceRelease agent 失败回调：只释放设备锁，MUST NOT 改变任务状态。
func deviceRelease(c *echo.Context) error {
	var req struct {
		TaskId int64 `json:"taskId"`
	}
	if err := c.Bind(&req); err != nil || req.TaskId == 0 {
		return c.JSON(http.StatusBadRequest, "参数错误")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	released, err := service.ReleaseDeviceByTask(ctx, req.TaskId)
	if err != nil {
		return global.ErrorHandler(c, err, "设备锁释放失败")
	}
	return model.SuccessApiResp(c, map[string]any{"released": released})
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
	event := "progress"
	task := model.Task{ID: *modelOutput.TaskId}
	if codexTask.IsFinished {
		err := global.Database.Transaction(func(tx *gorm.DB) error {

			err := tx.Model(&task).Updates(model.Task{Status: "finish", Result: &codexTask}).Error
			if err != nil {
				global.Server.Logger.Error("数据库错误", "error", err)
				return errors.New("数据库错误")
			}

			err = tx.First(&task, model.Task{ID: *modelOutput.TaskId}).Error
			if err != nil {
				global.Server.Logger.Error("数据库错误", "error", err)
				return errors.New("数据库错误")
			}
			return nil
		})
		status = "finish"
		event = "finish"
		if err != nil {
			return global.ErrorHandler(c, err, "")
		}

		// 任务完成：显式释放该任务的设备锁（只删锁；失败仅日志，可人工兑底）
		if _, err := service.ReleaseDeviceByTask(ctx, *modelOutput.TaskId); err != nil {
			global.Server.Logger.Error("设备锁释放失败", "err", err)
		}

		global.Rdb.Del(ctx, TaskInfoKey+strconv.FormatInt(task.ID, 10))
	}

	global.Rdb.Set(
		ctx,
		TaskInfoKey+strconv.FormatInt(task.ID, 10),
		model.CacheTask{Current: codexTask.WindowEnd, Total: codexTask.Total},
		0)

	message := &sse.Message{Type: sse.Type("task")}
	message.AppendData(model.SseResp{
		Event:  event,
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
