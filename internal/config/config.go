package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	Driller Driller `json:"driller"`
}

type Driller struct {
	Host  string `json:"host"`
	Token string `json:"token"`
}

func Load() (Config, error) {
	var cfg Config
	home, err := os.UserHomeDir()
	if err != nil {
		return cfg, fmt.Errorf("获取用户目录失败: %w", err)
	}
	path := filepath.Join(home, ".config", "gearbox", "config.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := createTemplate(path); err != nil {
			return cfg, fmt.Errorf("创建配置文件失败: %w", err)
		}
		return cfg, fmt.Errorf("已创建 %s，请填写 driller.host 和 driller.token 后重试", path)
	}
	if err != nil {
		return cfg, fmt.Errorf("读取配置文件失败: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("配置文件 %s 格式错误: %w", path, err)
	}
	return cfg, nil
}

func createTemplate(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	err = enc.Encode(Config{Driller: Driller{Host: "https://xxx", Token: "xxx"}})
	return errors.Join(err, file.Close())
}
