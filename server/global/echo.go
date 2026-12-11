package global

import (
	"agent-web/server/model"
	"agent-web/server/webdist"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

var Server *echo.Echo

func InitEchoServer() func() {

	Server = echo.New()

	// 1. 以追加模式打开（或创建）日志文件
	logFile, err := os.OpenFile(filepath.Join(DataAbsoluteDir, "server.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		Server.Logger.Error("日志文件错误", "err", err)
		os.Exit(1)
	}

	// 如需同时输出到控制台和文件，使用 io.MultiWriter；只写文件则直接传 logFile
	multiWriter := io.MultiWriter(os.Stdout, logFile)
	Server.Logger = slog.New(slog.NewJSONHandler(multiWriter, nil))

	Server.Use(middleware.RequestLogger())
	Server.Use(middleware.Recover())

	return func() {
		//Server.Logger.Info("日志文件关闭")
		log.Printf("close")
		logFile.Close()
	}

}

// InitStaticWeb 托管内嵌的 web 静态产物（根路径自动返回 index.html）。
// 顺序约定：必须在所有 API 路由注册之后调用。echo 路由静态段优先于通配，
// 先注册的 /task/*、/internal/*、/agent 不会被 /* 遮蔽；新增 API 路由时同样须先于本函数注册。
// 不引入缓冲类中间件，/task/sse 流式推送不受影响。
func InitStaticWeb() {
	sub, err := fs.Sub(webdist.FS, "public")
	if err != nil {
		Server.Logger.Error("failed to open embedded web assets", "error", err)
		return
	}
	Server.GET("/*", echo.WrapHandler(http.FileServer(http.FS(sub))))
}

func ErrorHandler(c *echo.Context, err error, message string) error {
	Server.Logger.Error(message, "error", err)
	return c.JSON(http.StatusInternalServerError, model.ApiResp{Code: http.StatusInternalServerError, Message: message})
}
