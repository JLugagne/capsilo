package app

import "github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"

var (
	_ authuc.AuthCommands       = (*App)(nil)
	_ authuc.AuthQueries        = (*App)(nil)
	_ authuc.PATCommands        = (*App)(nil)
	_ authuc.PATQueries         = (*App)(nil)
	_ authuc.OAuthCommands      = (*App)(nil)
	_ authuc.OAuthQueries       = (*App)(nil)
	_ authuc.RenderAuthCommands = (*App)(nil)
	_ authuc.RenderAuthQueries  = (*App)(nil)
	_ authuc.UserDirectoryAdmin = (*App)(nil)
)
