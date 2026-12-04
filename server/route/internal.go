package route

import (
	"agent-web/server/global"
	"agent-web/server/model"
	"net/http"

	"github.com/labstack/echo/v5"
)

func RouteInternal() {
	internalGroup := global.Server.Group("/internal")
	internalGroup.POST("/agent-result", agentResult)
}

func agentResult(c *echo.Context) error {

	var output model.ModelOutput

	if err := c.Bind(&output); err != nil {
		return c.JSON(http.StatusInternalServerError, "error")
	}

	if output.TaskId == nil {
		return c.JSON(http.StatusOK, "缺少任务id")
	}

	task := model.Task{ID: *output.TaskId}
	result := global.Database.Model(&task).Updates(model.Task{Status: "finish"})

	if result.Error != nil {
		return c.JSON(http.StatusInternalServerError, "数据库错误")
	}

	return c.NoContent(http.StatusOK)
}
