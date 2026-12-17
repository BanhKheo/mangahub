package core

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/core/store"
	"mangahub/backend/internal/rpc"
	"mangahub/backend/internal/sqlitedb"
	"mangahub/pkg/utils"
)

// AuthService registers and logs in users against the backend's users table
// (F01). Passwords are stored as bcrypt hashes; a successful login returns a JWT.
type AuthService struct {
	accounts *store.Accounts
	tokens   *auth.TokenManager
	log      *slog.Logger
}

// Register creates an account (UC-001) and logs the user in.
func (s *AuthService) Register(ctx context.Context, username, email, password string) (Session, error) {
	username = strings.TrimSpace(username)
	email = strings.ToLower(strings.TrimSpace(email))
	if err := utils.ValidateUsername(username); err != nil {
		return Session{}, rpc.Invalid("%v", err)
	}
	if email != "" {
		if err := utils.ValidateEmail(email); err != nil {
			return Session{}, rpc.Invalid("%v", err)
		}
	}
	if err := utils.ValidatePassword(password); err != nil {
		return Session{}, rpc.Invalid("%v", err)
	}

	if taken, err := s.accounts.UsernameTaken(ctx, username); err != nil {
		return Session{}, rpc.Internal(s.log, "check username", err)
	} else if taken {
		return Session{}, status.Errorf(codes.AlreadyExists, "username %q already exists", username)
	}
	if email != "" {
		if taken, err := s.accounts.EmailTaken(ctx, email); err != nil {
			return Session{}, rpc.Internal(s.log, "check email", err)
		} else if taken {
			return Session{}, status.Errorf(codes.AlreadyExists, "email %q is already registered", email)
		}
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		return Session{}, rpc.Internal(s.log, "hash password", err)
	}
	u, err := s.accounts.Create(ctx, store.User{Username: username, Email: email, PasswordHash: hash, Role: auth.RoleUser})
	if errors.Is(err, sqlitedb.ErrConflict) {
		return Session{}, status.Error(codes.AlreadyExists, "username or email already exists")
	}
	if err != nil {
		return Session{}, rpc.Internal(s.log, "create user", err)
	}
	s.log.Info("user registered", "user_id", u.ID, "username", u.Username)
	return s.issue(u)
}

// Login checks a username (or email) and password (UC-002).
func (s *AuthService) Login(ctx context.Context, login, password string) (Session, error) {
	login = strings.TrimSpace(login)
	if login == "" || password == "" {
		return Session{}, rpc.Invalid("username and password are required")
	}
	// An unknown user and a wrong password get the same answer, so the
	// response does not reveal which usernames exist.
	u, err := s.accounts.FindByLogin(ctx, login)
	if err != nil && !errors.Is(err, sqlitedb.ErrNotFound) {
		return Session{}, rpc.Internal(s.log, "find user", err)
	}
	if err != nil || !auth.CheckPassword(u.PasswordHash, password) {
		return Session{}, status.Error(codes.Unauthenticated, "invalid username or password")
	}
	return s.issue(u)
}

// Refresh trades a still-valid token for a new one (F-3). The account is read
// again, so a deleted user or a changed role does not live on in new tokens.
func (s *AuthService) Refresh(ctx context.Context) (Session, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return Session{}, err
	}
	u, err := s.accounts.FindByID(ctx, c.UserID)
	if errors.Is(err, sqlitedb.ErrNotFound) {
		return Session{}, status.Error(codes.Unauthenticated, "this account no longer exists")
	}
	if err != nil {
		return Session{}, rpc.Internal(s.log, "find user", err)
	}
	return s.issue(u)
}

func (s *AuthService) issue(u store.User) (Session, error) {
	token, expires, err := s.tokens.IssueWithExpiry(u.ID, u.Username, u.Role)
	if err != nil {
		return Session{}, rpc.Internal(s.log, "issue token", err)
	}
	// NumericDate keeps whole seconds, so this matches the token's exp claim.
	return Session{Token: token, ExpiresAt: expires.Unix(), User: accountFrom(u)}, nil
}

func accountFrom(u store.User) Account {
	return Account{ID: u.ID, Username: u.Username, Role: u.Role, Email: u.Email, CreatedAt: u.CreatedAt}
}
