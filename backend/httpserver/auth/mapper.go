package auth

import "mangahub/backend/core"

func toAuth(s core.Session) authJSON {
	return authJSON{Token: s.Token, ExpiresAt: s.ExpiresAt, User: userJSON{
		ID: s.User.ID, Username: s.User.Username, Email: s.User.Email,
		Role: s.User.Role, CreatedAt: s.User.CreatedAt,
	}}
}
