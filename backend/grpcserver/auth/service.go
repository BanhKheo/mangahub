package auth

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"mangahub/backend/auth"
	"mangahub/backend/grpcserver/internal/rpc"
	"mangahub/backend/grpcserver/internal/storage/database"
	"mangahub/backend/grpcserver/internal/storage/user"
	pb "mangahub/gen/mangahubpb"
	"mangahub/pkg/utils"
)

type Service struct {
	pb.UnimplementedAuthServiceServer
	accounts *user.Accounts
	tokens   *auth.TokenManager
	log      *slog.Logger
}

func New(accounts *user.Accounts, tokens *auth.TokenManager, log *slog.Logger) *Service {
	return &Service{accounts: accounts, tokens: tokens, log: log}
}

// Register creates an account (UC-001) and logs the user in.
func (s *Service) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.AuthResponse, error) {
	username := strings.TrimSpace(req.GetUsername())
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))
	if err := utils.ValidateUsername(username); err != nil {
		return nil, rpc.Invalid("%v", err)
	}
	if email != "" {
		if err := utils.ValidateEmail(email); err != nil {
			return nil, rpc.Invalid("%v", err)
		}
	}
	if err := utils.ValidatePassword(req.GetPassword()); err != nil {
		return nil, rpc.Invalid("%v", err)
	}

	if taken, err := s.accounts.UsernameTaken(ctx, username); err != nil {
		return nil, rpc.Internal(s.log, "check username", err)
	} else if taken {
		return nil, status.Errorf(codes.AlreadyExists, "username %q already exists", username)
	}
	if email != "" {
		if taken, err := s.accounts.EmailTaken(ctx, email); err != nil {
			return nil, rpc.Internal(s.log, "check email", err)
		} else if taken {
			return nil, status.Errorf(codes.AlreadyExists, "email %q is already registered", email)
		}
	}

	hash, err := auth.HashPassword(req.GetPassword())
	if err != nil {
		return nil, rpc.Internal(s.log, "hash password", err)
	}
	u, err := s.accounts.Create(ctx, user.User{Username: username, Email: email, PasswordHash: hash, Role: auth.RoleUser})
	if errors.Is(err, database.ErrConflict) {
		return nil, status.Error(codes.AlreadyExists, "username or email already exists")
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "create user", err)
	}
	s.log.Info("user registered", "user_id", u.ID, "username", u.Username)
	return s.issue(u)
}

// Login checks a username (or email) and password (UC-002).
func (s *Service) Login(ctx context.Context, req *pb.LoginRequest) (*pb.AuthResponse, error) {
	login := strings.TrimSpace(req.GetUsername())
	if login == "" || req.GetPassword() == "" {
		return nil, rpc.Invalid("username and password are required")
	}
	u, err := s.accounts.FindByLogin(ctx, login)
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "account %q not found, register first", login)
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "find user", err)
	}
	if !auth.CheckPassword(u.PasswordHash, req.GetPassword()) {
		return nil, status.Error(codes.Unauthenticated, "invalid credentials")
	}
	return s.issue(u)
}

// Refresh trades a still-valid token for a new one (F-3). The account is read
// again, so a deleted user or a changed role does not live on in new tokens.
func (s *Service) Refresh(ctx context.Context, _ *pb.RefreshRequest) (*pb.AuthResponse, error) {
	c, err := rpc.CurrentUser(ctx)
	if err != nil {
		return nil, err
	}
	u, err := s.accounts.FindByID(ctx, c.UserID)
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Error(codes.Unauthenticated, "this account no longer exists")
	}
	if err != nil {
		return nil, rpc.Internal(s.log, "find user", err)
	}
	return s.issue(u)
}

func (s *Service) issue(u user.User) (*pb.AuthResponse, error) {
	token, err := s.tokens.Issue(u.ID, u.Username, u.Role)
	if err != nil {
		return nil, rpc.Internal(s.log, "issue token", err)
	}
	return &pb.AuthResponse{Token: token, User: userToPB(u)}, nil
}

func userToPB(u user.User) *pb.User {
	return &pb.User{Id: u.ID, Username: u.Username, Role: u.Role, Email: u.Email, CreatedAtUnix: u.CreatedAt}
}
