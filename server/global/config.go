package global

import (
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
		os.Exit(1)
	}

	if err := v.Unmarshal(&Config); err != nil {
		os.Exit(1)
	}
}
