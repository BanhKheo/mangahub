package api

type User struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	CreatedAt int64  `json:"created_at"`
}

type Session struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
	User      User   `json:"user"`
}

func (c *Client) Register(username, email, password string) (Session, error) {
	return fetch[Session](c, "POST", "/auth/register", map[string]string{"username": username, "email": email, "password": password})
}

func (c *Client) Login(username, password string) (Session, error) {
	return fetch[Session](c, "POST", "/auth/login", map[string]string{"username": username, "password": password})
}

func (c *Client) Me() (Session, error) {
	return fetch[Session](c, "GET", "/auth/me", nil)
}

// Refresh trades a still-valid token for a new one.
func (c *Client) Refresh() (Session, error) {
	return fetch[Session](c, "POST", "/auth/refresh", nil)
}
