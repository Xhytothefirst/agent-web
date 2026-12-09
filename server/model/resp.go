package model

import (
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v5"
)

type ApiResp struct {
	Code    uint   `json:"code"`
	Data    any    `json:"data"`
	Message string `json:"message"`
}

type SseResp struct {
	Event     string       `json:"event"` // create | progress | finish
	TaskId    int64        `json:"taskId"`
	TaskName  string       `json:"taskName"`
	Progress  TaskProgress `json:"progress"`
	Status    string       `json:"status"`
	UpdatedAt *LocalTime   `json:"updatedAt"`
}

type PageResult[T any] struct {
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
	Total    int64 `json:"total"`
	List     []T   `json:"list"`
}

func SuccessApiResp(c *echo.Context, data any) error {

	return c.JSON(http.StatusOK, ApiResp{http.StatusOK, data, "ok"})
}

func FailApiResp(c *echo.Context, message string) error {
	return c.JSON(http.StatusInternalServerError, ApiResp{Code: http.StatusInternalServerError, Message: message})
}

// FailApiRespWithData 失败响应携带结构化数据（如设备占用信息）。
func FailApiRespWithData(c *echo.Context, message string, data any) error {
	return c.JSON(http.StatusInternalServerError, ApiResp{Code: http.StatusInternalServerError, Data: data, Message: message})
}

func (resp SseResp) ToSseEvent() string {
	event, _ := json.Marshal(resp)

	return string(event)
}
