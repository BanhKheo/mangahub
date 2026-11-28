package core

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "mangahub/gen/mangahubpb"
	"mangahub/internal/auth"
	"mangahub/internal/user"
	"mangahub/pkg/database"
	"mangahub/pkg/utils"
)

type authServer struct {
	pb.UnimplementedAuthServiceServer
	*Service
}

// Register creates an account (UC-001) and logs the user in.
func (s *authServer) Register(ctx context.Context, req *pb.RegisterRequest) (*pb.AuthResponse, error) {
	username := strings.TrimSpace(req.GetUsername())
	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))
	if err := utils.ValidateUsername(username); err != nil {
		return nil, invalid("%v", err)
	}
	if email != "" {
		if err := utils.ValidateEmail(email); err != nil {
			return nil, invalid("%v", err)
		}
	}
	if err := utils.ValidatePassword(req.GetPassword()); err != nil {
		return nil, invalid("%v", err)
	}

	if taken, err := s.users.UsernameTaken(ctx, username); err != nil {
		return nil, internal(s.log, "check username", err)
	} else if taken {
		return nil, status.Errorf(codes.AlreadyExists, "username %q already exists", username)
	}
	if email != "" {
		if taken, err := s.users.EmailTaken(ctx, email); err != nil {
			return nil, internal(s.log, "check email", err)
		} else if taken {
			return nil, status.Errorf(codes.AlreadyExists, "email %q is already registered", email)
		}
	}

	hash, err := auth.HashPassword(req.GetPassword())
	if err != nil {
		return nil, internal(s.log, "hash password", err)
	}
	u, err := s.users.Create(ctx, user.User{Username: username, Email: email, PasswordHash: hash, Role: auth.RoleUser})
	if errors.Is(err, database.ErrConflict) {
		return nil, status.Error(codes.AlreadyExists, "username or email already exists")
	}
	if err != nil {
		return nil, internal(s.log, "create user", err)
	}
	s.log.Info("user registered", "user_id", u.ID, "username", u.Username)
	return s.issue(u)
}

// Login checks a username (or email) and password (UC-002).
func (s *authServer) Login(ctx context.Context, req *pb.LoginRequest) (*pb.AuthResponse, error) {
	login := strings.TrimSpace(req.GetUsername())
	if login == "" || req.GetPassword() == "" {
		return nil, invalid("username and password are required")
	}
	u, err := s.users.FindByLogin(ctx, login)
	if errors.Is(err, database.ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "account %q not found, register first", login)
	}
	if err != nil {
		return nil, internal(s.log, "find user", err)
	}
	if !auth.CheckPassword(u.PasswordHash, req.GetPassword()) {
		return nil, status.Error(codes.Unauthenticated, "invalid credentials")
	}
	return s.issue(u)
}

func (s *authServer) issue(u user.User) (*pb.AuthResponse, error) {
	token, err := s.tokens.Issue(u.ID, u.Username, u.Role)
	if err != nil {
		return nil, internal(s.log, "issue token", err)
	}
	return &pb.AuthResponse{Token: token, User: userToPB(u)}, nil
}
