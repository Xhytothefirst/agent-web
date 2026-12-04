package model

import (
	"encoding/json/v2"
	"net/http"
)

type ApiResp struct {
	Code    uint   `json:"code"`
	Data    any    `json:"data"`
	Message string `json:"message"`
}

type SseResp struct {
	TaskId int64  `json:"taskId"`
	Status string `json:"status"`
}

func SuccessApiResp(data any) ApiResp {

	return ApiResp{http.StatusOK, data, "ok"}
}

func FailApiResp(message string) ApiResp {
	return ApiResp{Code: http.StatusInternalServerError, Message: message}
}

func (resp SseResp) ToSseEvent() string {
	event, _ := json.Marshal(resp)

	return string(event)
}
