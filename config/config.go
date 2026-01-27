package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Port           int           `yaml:"port"`
	AccessDuration time.Duration `yaml:"access_duration"`
	BanDuration    time.Duration `yaml:"ban_duration"`
	MaxAttempts    int           `yaml:"max_attempts"`
	BanGroup       string        `yaml:"ban_group"`
	Kerio          KerioConfig   `yaml:"kerio"`
	Secrets        []Secret      `yaml:"secrets"`
	LocalNetworks  []string      `yaml:"local_networks"`
	Data           DataConfig    `yaml:"data"`
}

type KerioConfig struct {
	URL      string `yaml:"url"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	Insecure bool   `yaml:"insecure"`
}

type Secret struct {
	Words  [2]string `yaml:"words"`
	Groups []string  `yaml:"groups"`
}

type DataConfig struct {
	LogFile         string `yaml:"log_file"`
	PermissionsFile string `yaml:"permissions_file"`
	BansFile        string `yaml:"bans_file"`
}

// Load загружает конфиг из файла
// Порядок поиска: ./config.yaml -> ~/.local/config/tuk-tuk.yaml
func Load() (*Config, error) {
	paths := []string{
		"config.yaml",
	}

	// Добавляем путь в домашней директории
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".local", "config", "tuk-tuk.yaml"))
	}

	var data []byte
	var err error
	var usedPath string

	for _, p := range paths {
		data, err = os.ReadFile(p)
		if err == nil {
			usedPath = p
			break
		}
	}

	if data == nil {
		return nil, fmt.Errorf("config not found in: %v", paths)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", usedPath, err)
	}

	// Значения по умолчанию
	if cfg.Port == 0 {
		cfg.Port = 8080
	}
	if cfg.AccessDuration == 0 {
		cfg.AccessDuration = time.Hour
	}
	if cfg.BanDuration == 0 {
		cfg.BanDuration = 24 * time.Hour
	}
	if cfg.MaxAttempts == 0 {
		cfg.MaxAttempts = 5
	}
	if cfg.BanGroup == "" {
		cfg.BanGroup = "ban"
	}
	if cfg.Data.LogFile == "" {
		cfg.Data.LogFile = "tuk-tuk.log"
	}
	if cfg.Data.PermissionsFile == "" {
		cfg.Data.PermissionsFile = "permissions.txt"
	}
	if cfg.Data.BansFile == "" {
		cfg.Data.BansFile = "bans.txt"
	}

	return &cfg, nil
}

// FindSecretGroups ищет группы для пары слов
func (c *Config) FindSecretGroups(word1, word2 string) []string {
	for _, s := range c.Secrets {
		if s.Words[0] == word1 && s.Words[1] == word2 {
			return s.Groups
		}
	}
	return nil
}
