package service

import (
	"agent-web/server/global"
	"log"
	"os"
	"path/filepath"
	"uuid"
)

func InitTaskWorkspace() (*string, *string, error) {
	u := uuid.New().String()

	taskWorkspace := filepath.Join(global.WorkspaceAbsoluteDir, u)

	err := os.MkdirAll(taskWorkspace, 0755)
	if err != nil {
		return nil, nil, err
	}

	log.Printf("创建任务目录：%s", taskWorkspace)
	return &u, &taskWorkspace, nil
}
