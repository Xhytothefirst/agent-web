package global

import (
	"fmt"
	"os"

	"github.com/spf13/viper"
)

type ServerConfig struct {
	Model string `mapstructure:"model"`
}

var Config ServerConfig

func LoadConfig() {
	v := viper.New()
	v.SetConfigFile("./config.yaml")

	if err := v.ReadInConfig(); err != nil {
		fmt.Fprintln(os.Stderr, "读取 config.yaml 失败（需与可执行文件同目录，并从该目录启动）:", err)
		os.Exit(1)
	}

	if err := v.Unmarshal(&Config); err != nil {
		os.Exit(1)
	}
}
