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
	TaskId    int64        `json:"taskId"`
	TaskName  string       `json:"taskName"`
	Progress  TaskProgress `json:"progress"`
	Status    string       `json:"status"`
	UpdatedAt *LocalTime   `json:"updatedAt"`
}

func SuccessApiResp(c *echo.Context, data any) error {

	return c.JSON(http.StatusOK, ApiResp{http.StatusOK, data, "ok"})
}

func FailApiResp(c *echo.Context, message string) error {
	return c.JSON(http.StatusInternalServerError, ApiResp{Code: http.StatusInternalServerError, Message: message})
}

func (resp SseResp) ToSseEvent() string {
	event, _ := json.Marshal(resp)

	return string(event)
}
