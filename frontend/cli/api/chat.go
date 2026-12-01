package api

import (
	"net/url"

	"mangahub/pkg/models"
)

type History struct {
	Room     string               `json:"room"`
	Messages []models.ChatMessage `json:"messages"`
}

func (c *Client) ChatHistory(room string) (History, error) {
	return fetch[History](c, "GET", "/chat/history?room="+url.QueryEscape(room), nil)
}
