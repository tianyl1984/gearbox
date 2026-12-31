package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Service struct {
	Host  string `json:"host"`
	Token string `json:"token"`
}

// Load 只解析本次使用的业务，已有配置无需补齐其他业务。
func Load(name string) (Service, error) {
	var cfg Service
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
		if name == "aria2" {
			return cfg, fmt.Errorf("已创建 %s，请填写 aria2.host，启用 RPC 密钥时填写 aria2.token 后重试", path)
		}
		return cfg, fmt.Errorf("已创建 %s，请填写 %s.host 和 %s.token 后重试", path, name, name)
	}
	if err != nil {
		return cfg, fmt.Errorf("读取配置文件失败: %w", err)
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(data, &sections); err != nil {
		return cfg, fmt.Errorf("配置文件 %s 格式错误: %w", path, err)
	}
	if section, ok := sections[name]; ok {
		if err := json.Unmarshal(section, &cfg); err != nil {
			return cfg, fmt.Errorf("配置文件 %s 中的 %s 格式错误: %w", path, name, err)
		}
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
	placeholder := Service{Host: "https://xxx", Token: "xxx"}
	err = enc.Encode(map[string]Service{
		"driller":   placeholder,
		"aliyunpan": placeholder,
		"aria2":     {Host: placeholder.Host},
		"tunnel":    placeholder,
	})
	return errors.Join(err, file.Close())
}
