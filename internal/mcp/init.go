// Package mcp is the composition root of the authenticated MCP server bounded context.
// Security invariant: always mounted on the backend pod alongside the control-plane API.
package mcp

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"sort"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/mcp/app"
	"github.com/JLugagne/capsilo/internal/mcp/bridge/artefactadapter"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	mcphttp "github.com/JLugagne/capsilo/internal/mcp/inbound/http"
	"github.com/JLugagne/capsilo/internal/pkg/buildinfo"
	"github.com/JLugagne/capsilo/internal/pkg/config"
	"github.com/JLugagne/capsilo/skills"
	"github.com/gorilla/mux"
)

type Deps struct {
	Router           *mux.Router
	RequireBearer    func(http.Handler) http.Handler
	FolderCmds       artefactuc.FolderCommands
	FolderQrys       artefactuc.FolderQueries
	ArtefactCmds     artefactuc.ArtefactCommands
	ArtefactQrys     artefactuc.ArtefactQueries
	ShareCmds        artefactuc.ShareCommands
	ShareQrys        artefactuc.ShareQueries
	CommentCmds      artefactuc.CommentCommands
	CommentQrys      artefactuc.CommentQueries
	NotifyCmds       artefactuc.NotificationCommands
	NotifyQrys       artefactuc.NotificationQueries
	DocDBCmds        artefactuc.ArtefactDocDBCommands
	DocDBQrys        artefactuc.ArtefactDocDBQueries
	UploadCmds       artefactuc.UploadCommands
	PreviewCmds      artefactuc.PreviewCommands
	TrashCmds        artefactuc.TrashCommands
	TrashQrys        artefactuc.TrashQueries
	TemplateCmds     artefactuc.TemplateCommands
	TemplateQrys     artefactuc.TemplateQueries
	PageCmds         artefactuc.PageCommands
	ProjectQrys      artefactuc.ProjectQueries
	TemplateUpgrades artefactuc.TemplateUpgrades
	VisitorFileCmds  artefactuc.VisitorFileCommands
	VisitorFileQrys  artefactuc.VisitorFileQueries
	ServerConfig     config.ServerConfig
	ArtefactsConfig  config.ArtefactsConfig
	DocDBConfig      config.DocDBConfig
}

type Module struct {
	app *app.App
}

// New builds the MCP module. It fails when the embedded skill cannot be assembled.
func New(d Deps) (*Module, error) {
	skill, err := buildSkill(skills.FS, skills.Name, buildinfo.Version())
	if err != nil {
		return nil, errors.Join(errors.New("build companion skill"), err)
	}
	ws := artefactadapter.New(artefactadapter.UseCases{
		FolderCmds:       d.FolderCmds,
		FolderQrys:       d.FolderQrys,
		ArtefactCmds:     d.ArtefactCmds,
		ArtefactQrys:     d.ArtefactQrys,
		ShareCmds:        d.ShareCmds,
		ShareQrys:        d.ShareQrys,
		CommentCmds:      d.CommentCmds,
		CommentQrys:      d.CommentQrys,
		NotifyCmds:       d.NotifyCmds,
		NotifyQrys:       d.NotifyQrys,
		DocDBCmds:        d.DocDBCmds,
		DocDBQrys:        d.DocDBQrys,
		UploadCmds:       d.UploadCmds,
		PreviewCmds:      d.PreviewCmds,
		TrashCmds:        d.TrashCmds,
		TrashQrys:        d.TrashQrys,
		TemplateCmds:     d.TemplateCmds,
		TemplateQrys:     d.TemplateQrys,
		PageCmds:         d.PageCmds,
		ProjectQrys:      d.ProjectQrys,
		TemplateUpgrades: d.TemplateUpgrades,
		VisitorFileCmds:  d.VisitorFileCmds,
		VisitorFileQrys:  d.VisitorFileQrys,
		Scheme:           d.ServerConfig.AppScheme,
		AppHost:          d.ServerConfig.AppHost,
	})
	application := app.New(app.Deps{
		Workspace: ws,
		Skill:     skill,
		AppOrigin: d.ServerConfig.AppOrigin(),
		Limits: domain.Limits{
			MaxFileSizeBytes:    d.ArtefactsConfig.MaxFileSizeBytes,
			MaxVersionSizeBytes: d.ArtefactsConfig.MaxVersionSizeBytes,
			DefaultDocDBBytes:   d.DocDBConfig.DefaultMaxSizeBytes,
			HardDocDBBytes:      d.DocDBConfig.HardMaxSizeBytes,
		},
	})
	if d.Router != nil {
		mcphttp.SetupRouter(d.Router, application, d.RequireBearer)
		rh, err := d.ServerConfig.RenderHost()
		if err != nil {
			return nil, errors.Join(errors.New("mcp: artefact host"), err)
		}
		api := d.Router.PathPrefix("/api/v1").Subrouter()
		mcphttp.SetupSkillRouter(api, application, rh)
	}
	return &Module{app: application}, nil
}

// buildSkill reads every file of the skill directory, stamps SKILL.md with version and
// returns the skill with SKILL.md first, then the other files sorted by path.
func buildSkill(fsys fs.FS, name, version string) (domain.Skill, error) {
	var files []domain.SkillFile
	err := fs.WalkDir(fsys, name, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		rel := p[len(name)+1:]
		files = append(files, domain.SkillFile{Path: path.Clean(rel), Content: string(b)})
		return nil
	})
	if err != nil {
		return domain.Skill{}, err
	}
	sort.Slice(files, func(i, j int) bool {
		a, b := files[i].Path, files[j].Path
		if (a == domain.SkillMDPath) != (b == domain.SkillMDPath) {
			return a == domain.SkillMDPath
		}
		return a < b
	})
	if len(files) == 0 || files[0].Path != domain.SkillMDPath {
		return domain.Skill{}, fmt.Errorf("skill %q has no %s", name, domain.SkillMDPath)
	}
	stamped, err := domain.StampSkillVersion(files[0].Content, version)
	if err != nil {
		return domain.Skill{}, err
	}
	files[0].Content = stamped
	desc, err := domain.SkillDescription(stamped)
	if err != nil {
		return domain.Skill{}, err
	}
	return domain.Skill{Name: name, Version: version, Description: desc, Files: files}, nil
}
