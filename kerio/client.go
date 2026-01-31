package kerio

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"sync/atomic"
)

type Client struct {
	url      string
	user     string
	password string
	client   *http.Client
	token    string
	reqID    int64
}

type rpcRequest struct {
	JsonRPC string      `json:"jsonrpc"`
	ID      int64       `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

type rpcResponse struct {
	JsonRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// New создает клиент Kerio
func New(url, user, password string, insecure bool) *Client {
	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure},
	}
	return &Client{
		url:      url + "/admin/api/jsonrpc",
		user:     user,
		password: password,
		client: &http.Client{
			Jar:       jar,
			Transport: transport,
		},
	}
}

func (c *Client) call(method string, params interface{}) (json.RawMessage, error) {
	id := atomic.AddInt64(&c.reqID, 1)
	req := rpcRequest{
		JsonRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequest("POST", c.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		httpReq.Header.Set("X-Token", c.token)
	}

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var rpcResp rpcResponse
	if err := json.Unmarshal(respBody, &rpcResp); err != nil {
		return nil, fmt.Errorf("unmarshal response: %w, body: %s", err, string(respBody))
	}

	if rpcResp.Error != nil {
		return nil, fmt.Errorf("rpc error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}

	return rpcResp.Result, nil
}

// Login авторизация в Kerio
func (c *Client) Login() error {
	params := map[string]interface{}{
		"userName": c.user,
		"password": c.password,
		"application": map[string]string{
			"name":    "Tuk-Tuk",
			"vendor":  "Custom",
			"version": "1.0",
		},
	}

	result, err := c.call("Session.login", params)
	if err != nil {
		return fmt.Errorf("login: %w", err)
	}

	var loginResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(result, &loginResp); err != nil {
		return fmt.Errorf("parse login response: %w", err)
	}

	c.token = loginResp.Token
	return nil
}

// Logout выход
func (c *Client) Logout() error {
	_, err := c.call("Session.logout", nil)
	return err
}

// GetGroupID возвращает ID группы по имени
func (c *Client) GetGroupID(name string) (string, error) {
	// Получаем список групп IP-адресов
	result, err := c.call("IpAddressGroups.getGroupList", nil)
	if err != nil {
		return "", fmt.Errorf("getGroupList: %w", err)
	}

	var resp struct {
		Groups []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(result, &resp); err != nil {
		return "", fmt.Errorf("unmarshal groups: %w", err)
	}

	for _, g := range resp.Groups {
		if g.Name == name {
			return g.ID, nil
		}
	}

	return "", fmt.Errorf("group not found: %s", name)
}

// AddIPToGroup добавляет IP в группу
func (c *Client) AddIPToGroup(groupID, groupName, ip, description string) error {
	// Параметры для создания новой записи
	// Используем структуру из отладочного скрипта debug_kerio2.py
	params := map[string]interface{}{
		"groups": []map[string]interface{}{
			{
				"id":             "", // пусто, чтобы создать новый
				"groupId":        groupID,
				"sharedId":       "",
				"groupName":      groupName,
				"description":    description,
				"type":           "Host",
				"enabled":        true,
				"status":         "StoreStatusClean",
				"host":           ip,
				"addr1":          "",
				"addr2":          "",
				"childGroupId":   "",
				"childGroupName": "",
			},
		},
	}

	result, err := c.call("IpAddressGroups.create", params)
	if err != nil {
		return fmt.Errorf("create entry: %w", err)
	}

	// Проверяем на наличие ошибок в ответе (как в питоне)
	var createResp struct {
		Errors []interface{} `json:"errors"`
	}
	if err := json.Unmarshal(result, &createResp); err != nil {
		// Если не удалось распарсить, возможно формат другой, но попробуем продолжить или вернуть ошибку
		// В данном случае просто вернем ошибку вызова, если структура совсем не та
		// Но лучше просто логировать или игнорировать если это не критично, но здесь критично
		return fmt.Errorf("parse create response: %w", err)
	}

	if len(createResp.Errors) > 0 {
		return fmt.Errorf("create validation errors: %v", createResp.Errors)
	}

	_, err = c.call("IpAddressGroups.apply", nil)
	return err
}

// RemoveIPFromGroup удаляет IP из группы
func (c *Client) RemoveIPFromGroup(groupID, ip string) error {
	// Получаем список записей группы
	result, err := c.call("IpAddressGroups.get", map[string]interface{}{
		"query": map[string]interface{}{
			"start": 0,
			"limit": 1000,
			"conditions": []map[string]interface{}{
				{"fieldName": "groupId", "comparator": "Eq", "value": groupID},
			},
		},
	})
	if err != nil {
		return err
	}

	var resp struct {
		List []struct {
			ID   string `json:"id"`
			Host string `json:"host"`
		} `json:"list"`
	}
	if err := json.Unmarshal(result, &resp); err != nil {
		return err
	}

	// Ищем запись с нужным IP
	var entryID string
	for _, e := range resp.List {
		if e.Host == ip {
			entryID = e.ID
			break
		}
	}

	if entryID == "" {
		return nil // IP не найден, ничего не делаем
	}

	// Удаляем запись
	// В debug_kerio2.py используется "list": [{"id": entry_id}]
	params := map[string]interface{}{
		"list": []map[string]string{
			{"id": entryID},
		},
	}
	if _, err := c.call("IpAddressGroups.remove", params); err != nil {
		return err
	}

	_, err = c.call("IpAddressGroups.apply", nil)
	return err
}
