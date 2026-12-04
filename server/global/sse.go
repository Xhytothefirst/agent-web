package global

import (
	"log/slog"
	"net/http"

	"github.com/tmaxmax/go-sse"
)

var SseServer *sse.Server
var SseTopic = "global_topic"

func InitSseServer() {
	SseServer = &sse.Server{
		Provider: &sse.Joe{}, // 默认内存 Pub/Sub 引擎
		Logger: func(_ *http.Request) *slog.Logger {
			return Server.Logger // 复用 Echo v5 的 slog.Logger
		},
		OnSession: func(w http.ResponseWriter, r *http.Request) ([]string, bool) {

			topics := []string{
				SseTopic,
			}
			return topics, true
		},
	}
}
