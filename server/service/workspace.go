package service

import (
	"log"
	"os"
	"path/filepath"
)

var workspace_relative_dir = "dewu_workspace"

var workspace_absolute_dir string

func InitTaskWorkspace(taskId string) (*string, error) {
	taskWorkspace := filepath.Join(workspace_absolute_dir, taskId)

	err := os.MkdirAll(taskWorkspace, 0755)
	if err != nil {
		return nil, err
	}

	log.Printf("创建任务目录：%s", taskWorkspace)
	return &taskWorkspace, nil
}

func InitWorkspace() {
	homeDir, _ := os.UserHomeDir()
	workspace_absolute_dir = filepath.Join(homeDir, workspace_relative_dir)

	err := os.MkdirAll(workspace_absolute_dir, 0755)
	if err != nil {
		log.Fatal("工作目录错误")
		os.Exit(1)
	}
	log.Printf("创建工作目录：%s", workspace_absolute_dir)
}
