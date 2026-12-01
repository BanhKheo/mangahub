package cli

import "mangahub/frontend/cli/api"

func newAPI(cfg cliConfig) *api.Client {
	return api.New(cfg.HTTPURL, cfg.Token)
}
