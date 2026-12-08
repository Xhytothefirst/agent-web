package service

import (
	"agent-web/server/global"
	"errors"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"uuid"

	"github.com/gabriel-vasile/mimetype"
)

func UploadFile(file *multipart.FileHeader, uploadPath string) (*string, error) {

	src, err := file.Open()
	defer src.Close()
	if err != nil {
		return nil, err
	}

	mime, err := mimetype.DetectReader(src)
	if err != nil {
		global.Server.Logger.Error("文件mimetype错误:", "error", err)
		return nil, errors.New("文件mimetype错误")
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		global.Server.Logger.Error("重置文件指针:", "error", err)
		return nil, errors.New("重置文件指针")
	}

	dst, err := os.Create(filepath.Join(uploadPath, uuid.NewV7().String()+mime.Extension()))
	if err != nil {
		global.Server.Logger.Error("创建新文件失败:", "error", err)
		return nil, errors.New("创建新文件失败")
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		global.Server.Logger.Error("复制文件失败:", "error", err)

		return nil, errors.New("复制文件失败")
	}

	path := dst.Name()
	return &path, nil
}
