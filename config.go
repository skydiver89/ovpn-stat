package main

import (
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server Server `yaml:"server"`
	Auth   Auth   `yaml:"auth"`
}

type Server struct {
	Log  string `yaml:"log"`
	Port string `yaml:"port"`
	// DuplicateCN соответствует опции --duplicate-cn сервера OpenVPN:
	// разрешены ли одновременные сессии одного пользователя с разных устройств.
	DuplicateCN bool `yaml:"duplicate_cn"`
}

type Auth struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

func (c *Config) load(fname string) error {
	yamlData, err := os.ReadFile(fname)
	if err != nil {
		return err
	}
	err = yaml.Unmarshal(yamlData, c)
	return err
}
