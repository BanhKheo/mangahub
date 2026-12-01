package auth

import pb "mangahub/gen/mangahubpb"

func (h *handler) toAuth(r *pb.AuthResponse) authJSON {
	out := authJSON{Token: r.GetToken(), User: userJSON{
		ID: r.GetUser().GetId(), Username: r.GetUser().GetUsername(), Email: r.GetUser().GetEmail(),
		Role: r.GetUser().GetRole(), CreatedAt: r.GetUser().GetCreatedAtUnix(),
	}}
	if claims, err := h.tokens.Verify(r.GetToken()); err == nil && claims.ExpiresAt != nil {
		out.ExpiresAt = claims.ExpiresAt.Unix()
	}
	return out
}
