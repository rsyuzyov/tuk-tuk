package manager

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"tuk-tuk/config"
	"tuk-tuk/kerio"
)

type Manager struct {
	cfg      *config.Config
	kerio    *kerio.Client
	mu       sync.Mutex
	attempts map[string][]time.Time // IP -> timestamps
	logger   *log.Logger
}

type Permission struct {
	IP      string
	Groups  []string
	Expires time.Time
}

type Ban struct {
	IP      string
	Expires time.Time
}

func New(cfg *config.Config, logger *log.Logger) (*Manager, error) {
	k := kerio.New(cfg.Kerio.URL, cfg.Kerio.User, cfg.Kerio.Password, cfg.Kerio.Insecure)
	if err := k.Login(); err != nil {
		return nil, fmt.Errorf("kerio login: %w", err)
	}

	return &Manager{
		cfg:      cfg,
		kerio:    k,
		attempts: make(map[string][]time.Time),
		logger:   logger,
	}, nil
}

// CheckAccess проверяет пару слов и предоставляет доступ
func (m *Manager) CheckAccess(ip, word1, word2 string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Проверяем, не забанен ли IP
	if m.isBanned(ip) {
		m.logger.Printf("[WARN] Banned IP tried access: %s", ip)
		return false, nil
	}

	// Ищем группы для секрета
	groups := m.cfg.FindSecretGroups(word1, word2)
	if groups == nil {
		m.recordFailedAttempt(ip)
		m.logger.Printf("[WARN] Invalid secret from %s", ip)
		return false, nil
	}

	// Добавляем IP во все группы
	for _, groupName := range groups {
		groupID, err := m.kerio.GetGroupID(groupName)
		if err != nil {
			m.logger.Printf("[ERROR] Group not found: %s, error: %v", groupName, err)
			m.recordFailedAttempt(ip)
			return false, nil
		}

		if err := m.kerio.AddIPToGroup(groupID, groupName, ip, "tuk-tuk auto"); err != nil {
			m.logger.Printf("[ERROR] Add IP to group %s: %v", groupName, err)
			return false, err
		}
		m.logger.Printf("[INFO] Added %s to group %s", ip, groupName)
	}

	// Записываем разрешение
	expires := time.Now().Add(m.cfg.AccessDuration)
	if err := m.savePermission(ip, groups, expires); err != nil {
		m.logger.Printf("[ERROR] Save permission: %v", err)
	}

	m.logger.Printf("[INFO] Access granted to %s for groups %v until %s", ip, groups, expires.Format(time.RFC3339))
	return true, nil
}

func (m *Manager) recordFailedAttempt(ip string) {
	now := time.Now()
	hour := now.Add(-time.Hour)

	// Удаляем старые попытки
	var recent []time.Time
	for _, t := range m.attempts[ip] {
		if t.After(hour) {
			recent = append(recent, t)
		}
	}
	recent = append(recent, now)
	m.attempts[ip] = recent

	// Проверяем лимит
	if len(recent) >= m.cfg.MaxAttempts {
		m.banIP(ip)
	}
}

func (m *Manager) banIP(ip string) {
	groupID, err := m.kerio.GetGroupID(m.cfg.BanGroup)
	if err != nil {
		m.logger.Printf("[ERROR] Ban group not found: %v", err)
		return
	}

	if err := m.kerio.AddIPToGroup(groupID, m.cfg.BanGroup, ip, "tuk-tuk ban"); err != nil {
		m.logger.Printf("[ERROR] Add to ban group: %v", err)
		return
	}

	expires := time.Now().Add(m.cfg.BanDuration)
	if err := m.saveBan(ip, expires); err != nil {
		m.logger.Printf("[ERROR] Save ban: %v", err)
	}

	m.logger.Printf("[WARN] Banned IP %s until %s", ip, expires.Format(time.RFC3339))
	delete(m.attempts, ip)
}

func (m *Manager) isBanned(ip string) bool {
	bans, _ := m.loadBansFromFile()
	for _, b := range bans {
		if b.IP == ip && time.Now().Before(b.Expires) {
			return true
		}
	}
	return false
}

func (m *Manager) savePermission(ip string, groups []string, expires time.Time) error {
	f, err := os.OpenFile(m.cfg.Data.PermissionsFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	line := fmt.Sprintf("%s|%s|%s\n", ip, strings.Join(groups, ","), expires.Format(time.RFC3339))
	_, err = f.WriteString(line)
	return err
}

func (m *Manager) saveBan(ip string, expires time.Time) error {
	f, err := os.OpenFile(m.cfg.Data.BansFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	line := fmt.Sprintf("%s|%s\n", ip, expires.Format(time.RFC3339))
	_, err = f.WriteString(line)
	return err
}

func (m *Manager) loadPermissionsFromFile() ([]Permission, error) {
	f, err := os.Open(m.cfg.Data.PermissionsFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var result []Permission
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		parts := strings.Split(scanner.Text(), "|")
		if len(parts) != 3 {
			continue
		}
		expires, err := time.Parse(time.RFC3339, parts[2])
		if err != nil {
			continue
		}
		result = append(result, Permission{
			IP:      parts[0],
			Groups:  strings.Split(parts[1], ","),
			Expires: expires,
		})
	}
	return result, scanner.Err()
}

func (m *Manager) loadBansFromFile() ([]Ban, error) {
	f, err := os.Open(m.cfg.Data.BansFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var result []Ban
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		parts := strings.Split(scanner.Text(), "|")
		if len(parts) != 2 {
			continue
		}
		expires, err := time.Parse(time.RFC3339, parts[1])
		if err != nil {
			continue
		}
		result = append(result, Ban{
			IP:      parts[0],
			Expires: expires,
		})
	}
	return result, scanner.Err()
}

// CleanupExpired удаляет истекшие разрешения и баны
func (m *Manager) CleanupExpired() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()

	// Очистка разрешений
	permissions, err := m.loadPermissionsFromFile()
	if err != nil {
		m.logger.Printf("[ERROR] Load permissions: %v", err)
	} else {
		var active []Permission
		for _, p := range permissions {
			if now.Before(p.Expires) {
				active = append(active, p)
			} else {
				for _, groupName := range p.Groups {
					groupID, err := m.kerio.GetGroupID(groupName)
					if err != nil {
						m.logger.Printf("[ERROR] Get group ID: %v", err)
						continue
					}
					if err := m.kerio.RemoveIPFromGroup(groupID, p.IP); err != nil {
						m.logger.Printf("[ERROR] Remove IP: %v", err)
					} else {
						m.logger.Printf("[INFO] Removed %s from group %s (expired)", p.IP, groupName)
					}
				}
			}
		}
		m.rewritePermissions(active)
	}

	// Очистка банов
	bans, err := m.loadBansFromFile()
	if err != nil {
		m.logger.Printf("[ERROR] Load bans: %v", err)
	} else {
		var activeBans []Ban
		for _, b := range bans {
			if now.Before(b.Expires) {
				activeBans = append(activeBans, b)
			} else {
				groupID, err := m.kerio.GetGroupID(m.cfg.BanGroup)
				if err != nil {
					m.logger.Printf("[ERROR] Get ban group: %v", err)
					continue
				}
				if err := m.kerio.RemoveIPFromGroup(groupID, b.IP); err != nil {
					m.logger.Printf("[ERROR] Remove ban: %v", err)
				} else {
					m.logger.Printf("[INFO] Unbanned %s (expired)", b.IP)
				}
			}
		}
		m.rewriteBans(activeBans)
	}
}

func (m *Manager) rewritePermissions(perms []Permission) {
	m.rewriteFile(m.cfg.Data.PermissionsFile, func(w io.Writer) {
		for _, p := range perms {
			fmt.Fprintf(w, "%s|%s|%s\n", p.IP, strings.Join(p.Groups, ","), p.Expires.Format(time.RFC3339))
		}
	})
}

func (m *Manager) rewriteBans(bans []Ban) {
	m.rewriteFile(m.cfg.Data.BansFile, func(w io.Writer) {
		for _, b := range bans {
			fmt.Fprintf(w, "%s|%s\n", b.IP, b.Expires.Format(time.RFC3339))
		}
	})
}

func (m *Manager) rewriteFile(path string, write func(io.Writer)) {
	f, err := os.Create(path)
	if err != nil {
		m.logger.Printf("[ERROR] Rewrite file %s: %v", path, err)
		return
	}
	defer f.Close()
	write(f)
}

// StartCleanupRoutine запускает фоновую очистку
func (m *Manager) StartCleanupRoutine(stop <-chan struct{}) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			m.CleanupExpired()
		case <-stop:
			return
		}
	}
}

// Close закрывает соединение с Kerio
func (m *Manager) Close() error {
	return m.kerio.Logout()
}
