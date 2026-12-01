package auth

type registerRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userJSON struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Email     string `json:"email,omitempty"`
	Role      string `json:"role"`
	CreatedAt int64  `json:"created_at,omitempty"`
}

type authJSON struct {
	Token     string   `json:"token"`
	ExpiresAt int64    `json:"expires_at"`
	User      userJSON `json:"user"`
}

type meResponse struct {
	User      userJSON `json:"user"`
	ExpiresAt int64    `json:"expires_at"`
}
