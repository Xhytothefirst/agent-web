package service

import (
	"log"
	"os"
	"path/filepath"
	"uuid"
)

var WorkspaceRelativeDir = "dewu_workspace"

var WorkspaceAbsoluteDir string

func InitTaskWorkspace() (*string, *string, error) {
	u := uuid.New().String()

	taskWorkspace := filepath.Join(WorkspaceAbsoluteDir, u)

	err := os.MkdirAll(taskWorkspace, 0755)
	if err != nil {
		return nil, nil, err
	}

	log.Printf("创建任务目录：%s", taskWorkspace)
	return &u, &taskWorkspace, nil
}

func InitWorkspace() {
	homeDir, _ := os.UserHomeDir()
	WorkspaceAbsoluteDir = filepath.Join(homeDir, WorkspaceRelativeDir)

	err := os.MkdirAll(WorkspaceAbsoluteDir, 0755)
	if err != nil {
		log.Fatal("工作目录错误")
		os.Exit(1)
	}
	log.Printf("创建工作目录：%s", WorkspaceAbsoluteDir)
}
