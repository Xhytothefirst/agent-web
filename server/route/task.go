package route

import (
	"agent-web/server/global"
	"agent-web/server/model"
	pb "agent-web/server/pb/protos"
	"agent-web/server/service"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/tmaxmax/go-sse"
	"gorm.io/gorm"
)

const TaskInfoKey = "task_info:"

func RouteTask() {
	taskGroup := global.Server.Group("/task")
	taskGroup.GET("/info/:id", info)
	taskGroup.GET("/search", search)
	taskGroup.GET("/sse-event", func(c *echo.Context) error {
		message := &sse.Message{Type: sse.Type("task")}
		message.AppendData(model.SseResp{TaskId: 1, Status: "start"}.ToSseEvent())
		err := global.SseServer.Publish(message, global.SseTopic)
		if err != nil {
			return global.ErrorHandler(c, err, "事件发布错误")
		}
		return model.SuccessApiResp(c, "sse")
	})
	taskGroup.GET("/sse", echo.WrapHandler(global.SseServer))
	taskGroup.GET("/file-upload", func(c *echo.Context) error {
		file, err := c.FormFile("file")
		if err != nil {
			return model.FailApiResp(c, "文件解析失败")
		}

		path, err := service.UploadFile(file, service.WorkspaceAbsoluteDir)
		if err != nil {
			return err
		}

		return model.SuccessApiResp(c, path)
	})
	taskGroup.GET("/file-download", func(c *echo.Context) error {
		name, err := echo.QueryParam[string](c, "name")
		if err != nil || name == "" || name != filepath.Base(name) {
			return model.FailApiResp(c, "缺少文件名")
		}
		fsys := os.DirFS(service.WorkspaceAbsoluteDir)
		info, err := fs.Stat(fsys, name)
		if err != nil || info.IsDir() {
			return model.FailApiResp(c, "缺少该文件")
		}
		c.Response().Header().Set(echo.HeaderContentDisposition,
			fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, strings.ReplaceAll(name, `"`, `\"`), url.PathEscape(name)))
		return c.FileFS(name, fsys)
	})
	taskGroup.POST("/start", func(c *echo.Context) error {
		file, err := c.FormFile("file")
		if err != nil {
			return model.FailApiResp(c, "缺少文件")
		}

		uuid, workspace, err := service.InitTaskWorkspace()
		if err != nil {
			return global.ErrorHandler(c, err, "任务目录创建失败")
		}

		task := model.Task{
			Uuid:   *uuid,
			Name:   "价格对比",
			Status: "start",
		}
		var path *string
		global.Server.Logger.Info("任务开始")
		err = global.Database.Transaction(func(tx *gorm.DB) error {
			path, err = service.UploadFile(file, *workspace)
			if err != nil {
				global.Server.Logger.Error("文件保存失败", "err", err)
				return errors.New("文件保存失败")
			}

			quantity, err := service.CountDataQuantity(context.Background(), *path)
			if err != nil {
				global.Server.Logger.Error("数据量统计失败", "err", err)
				return errors.New("数据量统计失败")
			}

			task.DataQuantity = quantity.DataQuantity
			if result := tx.Save(&task); result.Error != nil {
				global.Server.Logger.Error("新建任务失败", "err", result.Error)
				return errors.New("新建任务失败")
			}

			return nil
		})
		if err != nil {
			return model.FailApiResp(c, err.Error())
		}

		// 超时预算仅覆盖 Redis 写入与 gRPC 启动；文件保存与统计（事务内）不占用此预算
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		global.Rdb.Set(
			ctx,
			TaskInfoKey+strconv.FormatInt(task.ID, 10),
			model.CacheTask{Current: 0, Total: task.DataQuantity},
			0)
		//grpc
		resp, err := global.AgentClient.StartTask(ctx, &pb.AgentReq{
			TaskId:     task.ID,
			Workspace:  *workspace,
			SourceFile: *path,
			Model:      global.Config.Model,
			Quantity:   uint32(task.DataQuantity),
		})
		if err != nil {
			global.Server.Logger.Error("RPC 调用失败", err)
			return errors.New("RPC 调用失败")
		}

		if !resp.Result {
			global.Server.Logger.Error("后台任务失败", err)
			return errors.New("后台任务失败")
		}

		//sse
		message := &sse.Message{Type: sse.Type("task")}
		message.AppendData(model.SseResp{
			TaskId:   task.ID,
			TaskName: task.Name,
			Status:   "start",
			Progress: model.TaskProgress{
				Current: 0,
				Total:   task.DataQuantity,
			},
			UpdatedAt: &task.UpdatedAt,
		}.ToSseEvent())
		err = global.SseServer.Publish(message, global.SseTopic)
		if err != nil {
			global.Server.Logger.Error("发送事件错误", err)
			return errors.New("发送事件错误")
		}
		taskResp, err := service.Copy[model.TaskResp](task)
		if err != nil {
			return global.ErrorHandler(c, err, "复制错误")
		}
		taskResp.Progress = &model.CacheTask{Current: 0, Total: task.DataQuantity}
		return model.SuccessApiResp(c, taskResp)
	})
	taskGroup.GET("/stop", func(c *echo.Context) error {

		return model.SuccessApiResp(c, nil)
	})
	taskGroup.GET("/target-file/:id", func(c *echo.Context) error {
		id, err := echo.PathParam[int64](c, "id")
		if err != nil {
			return model.FailApiResp(c, "参数错误")
		}
		var task model.Task
		err = global.Database.First(&task, model.Task{ID: id}).Error
		if err != nil || task.Result == nil {
			global.Server.Logger.Error("缺少结果", err)
			return model.FailApiResp(c, "缺少结果")
		}

		if task.Status != "finish" {
			return global.ErrorHandler(c, errors.New("任务未结束"), "任务未结束")
		}

		fsys := os.DirFS(task.Result.ModelOutput.Workspace)
		info, err := fs.Stat(fsys, task.Result.ModelOutput.Target_file)
		if err != nil || info.IsDir() {
			global.Server.Logger.Error("缺少该文件", err)
			return model.FailApiResp(c, "缺少该文件")
		}
		c.Response().Header().Set(echo.HeaderContentDisposition,
			fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, strings.ReplaceAll(info.Name(), `"`, `\"`), url.PathEscape(info.Name())))
		return c.FileFS(task.Result.ModelOutput.Target_file, fsys)

	})
	taskGroup.GET("/restart", func(c *echo.Context) error {
		return model.SuccessApiResp(c, nil)

	})
	taskGroup.GET("/data-quantity/:id", func(c *echo.Context) error {
		id, err := echo.PathParam[int64](c, "id")
		if err != nil {
			return model.FailApiResp(c, "参数错误")
		}
		var task model.Task
		if err := global.Database.First(&task, model.Task{ID: id}).Error; err != nil {
			return model.FailApiResp(c, "缺少任务")
		}
		workspace := filepath.Join(service.WorkspaceAbsoluteDir, task.Uuid)
		stats, err := service.CountWorkspaceData(c.Request().Context(), workspace)
		if err != nil {
			return model.FailApiResp(c, err.Error())
		}
		return model.SuccessApiResp(c, stats)
	})

}

func info(c *echo.Context) error {

	taskId, err := echo.PathParam[int64](c, "id")
	if err != nil {
		return global.ErrorHandler(c, err, "参数错误")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var task model.Task
	global.Database.First(&task, model.Task{ID: taskId})

	var cacheTask model.CacheTask
	cmd := global.Rdb.Get(
		ctx,
		TaskInfoKey+strconv.FormatInt(task.ID, 10),
	)
	scanErr := cmd.Scan(&cacheTask)
	if scanErr != nil {
		global.Server.Logger.Error("redis错误")
	}
	taskResp, err := service.Copy[model.TaskResp](task)
	if err != nil {
		return global.ErrorHandler(c, err, "复制错误")
	}
	if scanErr == nil {
		taskResp.Progress = &cacheTask
	}
	return model.SuccessApiResp(c, taskResp)
}

func search(c *echo.Context) error {

	var tasks []model.Task
	global.Database.Find(&tasks, model.Task{})
	taskResps, err := service.CopyVal[model.TaskResp](tasks)
	if err != nil {
		return global.ErrorHandler(c, err, "copy失败")
	}
	return model.SuccessApiResp(c, taskResps)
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
