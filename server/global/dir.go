package global

import (
	"log"
	"os"
	"path/filepath"
)

var WorkspaceRelativeDir = "agent_workspace"
var DataRelativeDir = "agent_data"

var WorkspaceAbsoluteDir string
var DataAbsoluteDir string

func InitWorkspace() {
	homeDir, _ := os.UserHomeDir()
	WorkspaceAbsoluteDir = filepath.Join(homeDir, WorkspaceRelativeDir)

	err := os.MkdirAll(WorkspaceAbsoluteDir, 0755)
	if err != nil {
		log.Fatalf("工作目录错误")
		os.Exit(1)
	}
	log.Printf("创建工作目录：%s", WorkspaceAbsoluteDir)
}

func InitDataDir() {
	homeDir, _ := os.UserHomeDir()
	DataAbsoluteDir = filepath.Join(homeDir, DataRelativeDir)

	err := os.MkdirAll(DataAbsoluteDir, 0755)
	if err != nil {
		log.Fatalf("数据目录错误")
		os.Exit(1)
	}

	log.Printf("创建数据目录：%s", DataAbsoluteDir)
}
