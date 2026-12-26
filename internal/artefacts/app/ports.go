package app

import "github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"

var (
	_ artefactuc.FolderCommands        = (*App)(nil)
	_ artefactuc.FolderQueries         = (*App)(nil)
	_ artefactuc.ArtefactCommands      = (*App)(nil)
	_ artefactuc.ArtefactQueries       = (*App)(nil)
	_ artefactuc.ShareCommands         = (*App)(nil)
	_ artefactuc.ShareQueries          = (*App)(nil)
	_ artefactuc.CommentCommands       = (*App)(nil)
	_ artefactuc.CommentQueries        = (*App)(nil)
	_ artefactuc.ArtefactDocDBCommands = (*App)(nil)
	_ artefactuc.ArtefactDocDBQueries  = (*App)(nil)
	_ artefactuc.RenderQueries         = (*App)(nil)
	_ artefactuc.UploadCommands        = (*App)(nil)
	_ artefactuc.PreviewCommands       = (*App)(nil)
	_ artefactuc.EventQueries          = (*App)(nil)
	_ artefactuc.ViewQueries           = (*App)(nil)
	_ artefactuc.SlugCommands          = (*App)(nil)
	_ artefactuc.SlugQueries           = (*App)(nil)
)
