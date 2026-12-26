package artefactadapter_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/mcp/app"
	"github.com/JLugagne/capsilo/internal/mcp/bridge/artefactadapter"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	bigMarker = "UNIQUE-FILE-BODY-MARKER"
	ownerUID  = adom.UserID("0b6f1c1e-9a43-4f5e-8f2a-1c2d3e4f5a6b")
)

type stubCmds struct {
	artefactuc.ArtefactCommands
	detail    *artefactuc.ArtefactDetail
	created   *artefactuc.CreateArtefactInput
	published *artefactuc.UpdateFilesInput
}

func (s *stubCmds) CreateArtefact(_ context.Context, _ *adom.Actor, in artefactuc.CreateArtefactInput) (*artefactuc.ArtefactDetail, error) {
	s.created = &in
	return s.detail, nil
}

func (s *stubCmds) PublishVersion(_ context.Context, _ *adom.Actor, _ adom.ArtefactID, in artefactuc.UpdateFilesInput) (*artefactuc.ArtefactDetail, error) {
	s.published = &in
	return s.detail, nil
}

func (s *stubCmds) RollbackVersion(context.Context, *adom.Actor, adom.ArtefactID, int, string, adom.Origin) (*artefactuc.ArtefactDetail, error) {
	return s.detail, nil
}

type stubQrys struct {
	artefactuc.ArtefactQueries
	detail *artefactuc.ArtefactDetail
}

func (s *stubQrys) GetArtefact(context.Context, *adom.Actor, adom.ArtefactID, *int) (*artefactuc.ArtefactDetail, error) {
	return s.detail, nil
}

type stubPageCmds struct {
	artefactuc.PageCommands
	detail *artefactuc.ArtefactDetail
	added  *artefactuc.PageInput
	origin adom.Origin
}

func (s *stubPageCmds) AddPage(_ context.Context, _ *adom.Actor, _ adom.ArtefactID, in artefactuc.PageInput, _ string, origin adom.Origin) (*artefactuc.ArtefactDetail, error) {
	s.added, s.origin = &in, origin
	return s.detail, nil
}

type stubProjectQrys struct {
	artefactuc.ProjectQueries
	list    []artefactuc.ArtefactSummary
	project string
}

func (s *stubProjectQrys) ListByProject(_ context.Context, _ *adom.Actor, project string) ([]artefactuc.ArtefactSummary, error) {
	s.project = project
	return s.list, nil
}

type fixture struct {
	adapter *artefactadapter.Adapter
	app     *app.App
	actor   domain.Actor
	id      string
	art     *adom.Artefact
	cmds    *stubCmds
	pages   *stubPageCmds
	detail  *artefactuc.ArtefactDetail
}

func newFixture(t *testing.T, files []adom.ArtefactFile, extra func(*artefactadapter.UseCases)) *fixture {
	t.Helper()
	now := time.Now()
	art, err := adom.NewArtefact(ownerUID, nil, "t", "d", "index.html", false, 0, now)
	require.NoError(t, err)
	if files == nil {
		files = []adom.ArtefactFile{
			{Path: "index.html", MIMEType: "text/html", Content: []byte("<html>" + bigMarker + "</html>"), SizeBytes: 30},
			{Path: "logo.png", MIMEType: "image/png", Content: []byte{0x89, 'P', 'N', 'G'}, SizeBytes: 4},
		}
	}
	ver := adom.NewArtefactVersion(art.ID(), 3, "init", ownerUID, files, now)
	d := &artefactuc.ArtefactDetail{
		Artefact: art, Role: adom.RoleOwner, Version: ver, Files: files,
		Pages:    []adom.Page{adom.RootPage(art), {Slug: "b", Title: "Design B", Kind: adom.KindCode, Dir: "pages/b", EntryFile: "index.html"}},
		Origin:   &adom.Origin{Source: adom.OriginMCP, Project: "shop"},
		Warnings: []adom.FileWarning{{Path: "index.html", Code: "ABSOLUTE_PATH", Ref: "/x.css", Message: "m"}},
	}
	cmds := &stubCmds{detail: d}
	pages := &stubPageCmds{detail: d}
	uc := artefactadapter.UseCases{
		ArtefactCmds: cmds, ArtefactQrys: &stubQrys{detail: d}, PageCmds: pages,
		Scheme: "https", AppHost: "app.example.com",
	}
	if extra != nil {
		extra(&uc)
	}
	ad := artefactadapter.New(uc)
	return &fixture{
		adapter: ad, app: app.New(app.Deps{Workspace: ad}), actor: domain.Actor{UserID: string(ownerUID)},
		id: string(art.ID()), art: art, cmds: cmds, pages: pages, detail: d,
	}
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return string(b)
}

func (f *fixture) tool(t *testing.T, name, args string) (domain.ToolResult, map[string]any) {
	t.Helper()
	res := f.app.CallTool(context.Background(), f.actor, name, json.RawMessage(args))
	if res.IsError {
		return res, nil
	}
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(res.Content[0].Text), &out))
	return res, out
}

func TestWriteToolsDoNotEchoFileContents(t *testing.T) {
	f := newFixture(t, nil, nil)
	ctx := context.Background()
	files := []artefactport.FilePayload{{Path: "index.html", Content: "x"}}
	cases := map[string]func() (any, error){
		"create": func() (any, error) {
			return f.adapter.CreateArtefact(ctx, f.actor, artefactport.ArtefactCreate{Title: "t", Files: files})
		},
		"update": func() (any, error) {
			return f.adapter.UpdateArtefactFiles(ctx, f.actor, artefactport.FilesUpdate{ArtefactID: f.id, Mode: "patch", Files: files})
		},
		"rollback": func() (any, error) {
			return f.adapter.RollbackVersion(ctx, f.actor, f.id, 1, "", artefactport.Origin{})
		},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			res, err := run()
			require.NoError(t, err)
			out := marshal(t, res)
			assert.NotContains(t, out, bigMarker)
			assert.NotContains(t, out, "content_base64")
			assert.NotContains(t, out, `"content"`)
			for _, want := range []string{`"index.html"`, `"logo.png"`, `"sha256"`, `"render_url"`, `"size_bytes"`, `"ABSOLUTE_PATH"`, `"pages"`} {
				assert.Contains(t, out, want)
			}
		})
	}
}

func TestGetArtefactReturnsManifestByDefault(t *testing.T) {
	f := newFixture(t, nil, nil)
	_, out := f.tool(t, "get_artefact", `{"artefact_id":"`+f.id+`"}`)
	require.NotNil(t, out)
	raw := marshal(t, out)
	assert.NotContains(t, raw, bigMarker, "contents are opt-in")
	assert.Contains(t, raw, `"sha256"`)
	assert.Equal(t, false, out["truncated"])
	pages := out["pages"].([]any)
	require.Len(t, pages, 2)
	assert.Equal(t, "/pages/b/", pages[1].(map[string]any)["render_path"])
	assert.Equal(t, "b--", pages[1].(map[string]any)["data_prefix"])
	assert.Equal(t, "pages/b/index.html", pages[1].(map[string]any)["entry_path"])
	assert.Equal(t, "/", pages[0].(map[string]any)["render_path"])
	assert.Equal(t, "mcp", out["artefact"].(map[string]any)["origin"].(map[string]any)["source"])
}

func TestGetArtefactContentByPathsAndIncludeContent(t *testing.T) {
	f := newFixture(t, nil, nil)
	_, out := f.tool(t, "get_artefact", `{"artefact_id":"`+f.id+`","paths":["index.html","nope.css"]}`)
	require.NotNil(t, out)
	files := out["files"].([]any)
	assert.Contains(t, files[0].(map[string]any)["content"], bigMarker)
	assert.NotContains(t, files[1].(map[string]any), "content_base64", "only the requested paths carry content")
	assert.Equal(t, []any{"nope.css"}, out["missing_paths"])

	_, out = f.tool(t, "get_artefact", `{"artefact_id":"`+f.id+`","include_content":true}`)
	files = out["files"].([]any)
	assert.Contains(t, files[0].(map[string]any)["content"], bigMarker)
	assert.Equal(t, "iVBORw==", files[1].(map[string]any)["content_base64"])
}

func TestGetArtefactCapsContent(t *testing.T) {
	big := strings.Repeat("a", 150<<10)
	f := newFixture(t, []adom.ArtefactFile{
		{Path: "a.js", MIMEType: "application/javascript", Content: []byte(big)},
		{Path: "b.js", MIMEType: "application/javascript", Content: []byte(big)},
	}, nil)
	_, out := f.tool(t, "get_artefact", `{"artefact_id":"`+f.id+`","include_content":true}`)
	require.NotNil(t, out)
	files := out["files"].([]any)
	assert.Equal(t, big, files[0].(map[string]any)["content"])
	assert.NotContains(t, files[1].(map[string]any), "content")
	assert.Contains(t, files[1].(map[string]any), "content_omitted")
	assert.Equal(t, true, out["truncated"])
}

func TestReadFileByLines(t *testing.T) {
	f := newFixture(t, []adom.ArtefactFile{
		{Path: "pages/b/app.js", MIMEType: "application/octet-stream", Content: []byte("l1\nl2\nl3\nl4\n")},
		{Path: "font.woff2", MIMEType: "font/woff2", Content: []byte{0, 1, 2}},
	}, nil)
	_, out := f.tool(t, "read_file", `{"artefact_id":"`+f.id+`","path":"/pages/b/app.js","offset":2,"limit":2}`)
	require.NotNil(t, out)
	assert.Equal(t, "l2\nl3\n", out["content"], "valid UTF-8 is read as text whatever the MIME type")
	assert.EqualValues(t, 4, out["total_lines"])
	assert.EqualValues(t, 4, out["next_offset"])
	assert.Equal(t, true, out["truncated"])

	_, out = f.tool(t, "read_file", `{"artefact_id":"`+f.id+`","path":"font.woff2"}`)
	assert.Equal(t, "AAEC", out["content_base64"])

	res, _ := f.tool(t, "read_file", `{"artefact_id":"`+f.id+`","path":"missing.js"}`)
	assert.True(t, res.IsError)
	assert.Contains(t, res.Content[0].Text, "missing.js")
}

func editFixture(t *testing.T) *fixture {
	return newFixture(t, []adom.ArtefactFile{
		{Path: "app.js", MIMEType: "application/javascript", Content: []byte("const a = 1;\nconst b = 1;\n")},
		{Path: "app.min.js", MIMEType: "application/javascript", Content: []byte("x"), GeneratedFrom: "app.tsx"},
	}, nil)
}

func TestEditArtefactFileSingleMatch(t *testing.T) {
	f := editFixture(t)
	_, out := f.tool(t, "edit_artefact_file", `{"artefact_id":"`+f.id+`","path":"app.js","old_string":"const a = 1;","new_string":"const a = 2;","origin":{"repository":"git@github.com:acme/shop.git","source":"web"}}`)
	require.NotNil(t, out)
	require.NotNil(t, f.cmds.published)
	p := f.cmds.published
	assert.Equal(t, "patch", p.Mode)
	assert.Equal(t, 3, p.ExpectedVersion, "the publish is pinned to the version that was read")
	require.Len(t, p.Files, 1)
	assert.Equal(t, "const a = 2;\nconst b = 1;\n", string(p.Files[0].Content))
	assert.Equal(t, adom.OriginMCP, p.Origin.Source)
	assert.Equal(t, "git@github.com:acme/shop.git", p.Origin.Repository)
	assert.EqualValues(t, 1, out["replacements"])
}

func TestEditArtefactFileRefusals(t *testing.T) {
	cases := map[string]struct{ args, want string }{
		"no match":         {`"path":"app.js","old_string":"const c","new_string":"x"`, "not found"},
		"multiple matches": {`"path":"app.js","old_string":" = 1;","new_string":" = 2;"`, "found 2 times"},
		"sha mismatch":     {`"path":"app.js","old_string":"const a","new_string":"let a","expected_sha256":"deadbeef"`, "expected_sha256"},
		"stale version":    {`"path":"app.js","old_string":"const a","new_string":"let a","expected_version":2`, "STALE_VERSION"},
		"generated file":   {`"path":"app.min.js","old_string":"x","new_string":"y"`, "app.tsx"},
		"empty old":        {`"path":"app.js","old_string":"","new_string":"y"`, "old_string"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := editFixture(t)
			res, _ := f.tool(t, "edit_artefact_file", `{"artefact_id":"`+f.id+`",`+c.args+`}`)
			require.True(t, res.IsError)
			assert.Contains(t, res.Content[0].Text, c.want)
			assert.Nil(t, f.cmds.published, "nothing is published on refusal")
		})
	}
}

func TestEditArtefactFileReplaceAll(t *testing.T) {
	f := editFixture(t)
	_, out := f.tool(t, "edit_artefact_file", `{"artefact_id":"`+f.id+`","path":"app.js","old_string":" = 1;","new_string":" = 2;","replace_all":true}`)
	require.NotNil(t, out)
	assert.Equal(t, "const a = 2;\nconst b = 2;\n", string(f.cmds.published.Files[0].Content))
	assert.EqualValues(t, 2, out["replacements"])
}

func TestCreateArtefactWithPagesForcesMCPOrigin(t *testing.T) {
	f := newFixture(t, nil, nil)
	_, out := f.tool(t, "create_artefact", `{"title":"Landing","pages":[
		{"title":"Design A","files":[{"path":"index.html","content":"<h1>A</h1>"}]},
		{"slug":"b","title":"Design B","template":"whiteboard"}
	],"origin":{"source":"web","project":"shop","branch":"main","commit":"abc1234","request":"Three landing variants","local_path":"/src/shop"}}`)
	require.NotNil(t, out)
	in := f.cmds.created
	require.NotNil(t, in)
	assert.Empty(t, in.Files)
	require.Len(t, in.Pages, 2)
	assert.Equal(t, "Design A", in.Pages[0].Title)
	assert.Equal(t, "index.html", in.Pages[0].Files[0].Path)
	assert.Equal(t, adom.KindCode, in.Pages[0].Kind)
	assert.Equal(t, "whiteboard", in.Pages[1].Template)
	assert.Equal(t, "b", in.Pages[1].Slug)
	assert.Equal(t, adom.Origin{Source: adom.OriginMCP, Project: "shop", Branch: "main", Commit: "abc1234", Request: "Three landing variants", LocalPath: "/src/shop"}, in.Origin)
}

func TestCreateArtefactRejectsBothContents(t *testing.T) {
	f := newFixture(t, nil, nil)
	res, _ := f.tool(t, "create_artefact", `{"title":"x","files":[{"path":"index.html","content":"a","content_base64":"YQ=="}]}`)
	require.True(t, res.IsError)
	assert.Contains(t, res.Content[0].Text, "either content or content_base64")
	assert.Nil(t, f.cmds.created)
}

func TestCreateFromTemplateWithPages(t *testing.T) {
	f := newFixture(t, nil, nil)
	_, out := f.tool(t, "create_from_template", `{"template":"presentation","title":"Deck","pages":[{"title":"Variant B","template":"presentation"}]}`)
	require.NotNil(t, out)
	in := f.cmds.created
	require.NotNil(t, in)
	require.Len(t, in.Pages, 2)
	assert.Equal(t, artefactuc.PageInput{Title: "Deck", Kind: adom.KindCode, Template: "presentation", Files: []adom.ArtefactFile{}}, in.Pages[0])
	assert.Equal(t, "Variant B", in.Pages[1].Title)
	assert.Equal(t, adom.OriginMCP, in.Origin.Source)
}

func TestAddPageFromTemplate(t *testing.T) {
	f := newFixture(t, nil, nil)
	_, out := f.tool(t, "add_page", `{"artefact_id":"https://app.example.com/edit/a/`+f.id+`","title":"Board","template":"whiteboard","origin":{"project":"shop"}}`)
	require.NotNil(t, out)
	require.NotNil(t, f.pages.added)
	assert.Equal(t, "whiteboard", f.pages.added.Template)
	assert.Equal(t, "Board", f.pages.added.Title)
	assert.Equal(t, adom.Origin{Source: adom.OriginMCP, Project: "shop"}, f.pages.origin)

	res, _ := f.tool(t, "add_page", `{"artefact_id":"`+f.id+`","title":"Empty"}`)
	assert.True(t, res.IsError, "a page needs a template or files")
}

type stubUploadCmds struct {
	artefactuc.UploadCommands
	t *testing.T
}

func (s stubUploadCmds) IssueCreateUploadGrant(_ context.Context, _ *adom.Actor, spec adom.UploadCreateSpec, _ string) (artefactuc.UploadGrantView, error) {
	if spec.Kind != adom.KindDocument {
		s.t.Fatalf("grant issued with kind %q", spec.Kind)
	}
	return artefactuc.UploadGrantView{Token: "create-tok", ExpiresAt: time.Now().Add(5 * time.Minute), Mode: adom.UploadModeReplace}, nil
}

func (s stubUploadCmds) IssueUploadGrant(_ context.Context, _ *adom.Actor, _ adom.ArtefactID, mode, _ string) (artefactuc.UploadGrantView, error) {
	return artefactuc.UploadGrantView{Token: "raw-tok", ExpiresAt: time.Now().Add(5 * time.Minute), Mode: mode}, nil
}

func TestCreateUploadURL(t *testing.T) {
	f := newFixture(t, nil, func(u *artefactadapter.UseCases) { u.UploadCmds = stubUploadCmds{t: t} })
	res, err := f.adapter.CreateUploadURL(context.Background(), f.actor, artefactport.UploadURLRequest{ArtefactID: "https://app.example.com/edit/a/" + f.id, Mode: "patch"})
	require.NoError(t, err)
	m := res.(map[string]any)
	assert.Equal(t, "https://app.example.com/api/v1/uploads/raw-tok", m["upload_url"])
	assert.Equal(t, f.id, m["artefact_id"])

	_, err = f.adapter.CreateUploadURL(context.Background(), f.actor, artefactport.UploadURLRequest{Title: "New", Kind: "Spreadsheet"})
	require.Error(t, err, "an invalid kind is refused before any grant is issued")
	assert.ErrorIs(t, err, adom.ErrInvalidKind)

	res, err = f.adapter.CreateUploadURL(context.Background(), f.actor, artefactport.UploadURLRequest{Title: "New", Kind: "document"})
	require.NoError(t, err)
	assert.Equal(t, true, res.(map[string]any)["creates_artefact"])
}

type stubPreviewCmds struct{}

func (stubPreviewCmds) IssuePreviewTicket(_ context.Context, _ *adom.Actor, _ adom.ArtefactID) (artefactuc.RenderTicketView, error) {
	return artefactuc.RenderTicketView{Ticket: "tk+/=", ExpiresAt: time.Now().Add(5 * time.Minute), Role: adom.RoleRead}, nil
}

func TestCreatePreviewURLPutsTicketInFragment(t *testing.T) {
	f := newFixture(t, nil, func(u *artefactadapter.UseCases) { u.PreviewCmds = stubPreviewCmds{} })
	res, err := f.adapter.CreatePreviewURL(context.Background(), f.actor, "https://app.example.com/edit/a/"+f.id)
	require.NoError(t, err)
	m := res.(map[string]any)
	assert.Equal(t, "https://app.example.com/a/"+f.id+"#capsilo-preview=tk%2B%2F%3D", m["preview_url"])
	assert.Equal(t, "read", m["role"])
}

func TestListArtefactsByProject(t *testing.T) {
	pq := &stubProjectQrys{}
	f := newFixture(t, nil, func(u *artefactadapter.UseCases) { u.ProjectQrys = pq })
	other, err := adom.NewArtefact(adom.UserID("1b6f1c1e-9a43-4f5e-8f2a-1c2d3e4f5a6b"), nil, "theirs", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	pq.list = []artefactuc.ArtefactSummary{
		{Artefact: f.art, Role: adom.RoleOwner, Origin: &adom.Origin{Source: adom.OriginMCP, Project: "shop"}},
		{Artefact: other, Role: adom.RoleEditor, Origin: &adom.Origin{Source: adom.OriginWeb, Project: "shop"}},
	}
	_, out := f.tool(t, "list_artefacts", `{"project":"shop","limit":1}`)
	require.NotNil(t, out)
	assert.Equal(t, "shop", pq.project)
	assert.EqualValues(t, 2, out["total"])
	assert.EqualValues(t, 1, out["next_offset"])
	items := out["artefacts"].([]any)
	require.Len(t, items, 1)
	assert.Equal(t, true, items[0].(map[string]any)["owned"])
	assert.Equal(t, "shop", items[0].(map[string]any)["origin"].(map[string]any)["project"])

	_, out = f.tool(t, "list_artefacts", `{"project":"shop","offset":1}`)
	items = out["artefacts"].([]any)
	require.Len(t, items, 1)
	assert.Equal(t, false, items[0].(map[string]any)["owned"])
	assert.NotContains(t, out, "next_offset")

	res, _ := f.tool(t, "list_artefacts", `{"project":"shop","public_only":true}`)
	assert.True(t, res.IsError)
}

type stubShares struct {
	artefactuc.ShareCommands
	artefactuc.ShareQueries
	shares  []*adom.Share
	removed string
}

func (s *stubShares) ListShares(context.Context, *adom.Actor, adom.ArtefactID) ([]*adom.Share, error) {
	return s.shares, nil
}

func (s *stubShares) RemoveShare(_ context.Context, _ *adom.Actor, _ adom.ArtefactID, _ adom.PrincipalType, principalID string) error {
	s.removed = principalID
	return nil
}

func TestUnshareByEmail(t *testing.T) {
	st := &stubShares{}
	f := newFixture(t, nil, func(u *artefactadapter.UseCases) { u.ShareCmds, u.ShareQrys = st, st })
	sh, err := adom.NewShare(f.art.ID(), adom.PrincipalUser, "2b6f1c1e-9a43-4f5e-8f2a-1c2d3e4f5a6b", "Bob@corp.io", adom.RoleRead, ownerUID, time.Now())
	require.NoError(t, err)
	st.shares = []*adom.Share{sh}

	res, _ := f.tool(t, "unshare_artefact", `{"artefact_id":"`+f.id+`","principal_type":"user","principal":"bob@corp.io"}`)
	require.False(t, res.IsError, res.Content[0].Text)
	assert.Equal(t, "2b6f1c1e-9a43-4f5e-8f2a-1c2d3e4f5a6b", st.removed)

	err = f.adapter.UnshareArtefact(context.Background(), f.actor, f.id, "user", "carol@corp.io")
	assert.True(t, errors.Is(err, adom.ErrShareNotFound))
}

func TestGetArtefactShowsTheConfiguredPublicLevelToOwnersOnly(t *testing.T) {
	f := newFixture(t, nil, nil)
	require.NoError(t, f.art.SetPublicAccess(adom.PublicAccessChange{Public: adom.AccessContribute, ConfirmAnonymousWrite: true}, time.Now()))
	f.art.RestorePublicAccessMode(adom.PublicAccessModeReadOnly)

	_, out := f.tool(t, "get_artefact", `{"artefact_id":"`+f.id+`"}`)
	art := out["artefact"].(map[string]any)
	assert.Equal(t, "read", art["public_access"])
	assert.Equal(t, "contribute", art["public_access_configured"])
	assert.NotEmpty(t, art["public_access_expires_at"])

	f.detail.Role = adom.RoleRead
	_, out = f.tool(t, "get_artefact", `{"artefact_id":"`+f.id+`"}`)
	art = out["artefact"].(map[string]any)
	assert.Equal(t, "read", art["public_access"])
	assert.NotContains(t, art, "public_access_configured")
}

func TestSummaryMapIncludesUploadsSlugAndPasswordFlag(t *testing.T) {
	f := newFixture(t, nil, nil)
	f.art.SetUploadsEnabled(true, time.Now())
	_, out := f.tool(t, "get_artefact", `{"artefact_id":"`+f.id+`"}`)
	require.NotNil(t, out)
	art := out["artefact"].(map[string]any)
	assert.Equal(t, true, art["uploads_enabled"])
	assert.Contains(t, art, "slug")
	assert.Equal(t, false, art["public_password"])
}

func TestReadAndEditFileRequireEditorRole(t *testing.T) {
	f := editFixture(t)
	f.detail.Role = adom.RoleContribute

	res, _ := f.tool(t, "read_file", `{"artefact_id":"`+f.id+`","path":"app.js"}`)
	require.True(t, res.IsError)
	assert.Contains(t, res.Content[0].Text, "FORBIDDEN")

	res, _ = f.tool(t, "edit_artefact_file", `{"artefact_id":"`+f.id+`","path":"app.js","old_string":"const a = 1;","new_string":"const a = 2;"}`)
	require.True(t, res.IsError)
	assert.Contains(t, res.Content[0].Text, "FORBIDDEN")
	assert.Nil(t, f.cmds.published)
}

func TestListVisitorFilesRejectsNegativePagination(t *testing.T) {
	f := newFixture(t, nil, nil)
	_, err := f.adapter.ListVisitorFiles(context.Background(), f.actor, f.id, "photos", false, -1, 0)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must not be negative")

	_, err = f.adapter.ListVisitorFiles(context.Background(), f.actor, f.id, "photos", false, 10, -5)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must not be negative")
}

type failingQrys struct {
	artefactuc.ArtefactQueries
	err error
}

func (s *failingQrys) GetArtefact(context.Context, *adom.Actor, adom.ArtefactID, *int) (*artefactuc.ArtefactDetail, error) {
	return nil, s.err
}

func TestAdapterSanitizesInternalErrors(t *testing.T) {
	ad := artefactadapter.New(artefactadapter.UseCases{
		ArtefactQrys: &failingQrys{err: errors.New("pq: relation secret_table does not exist")},
	})
	a := app.New(app.Deps{Workspace: ad})
	res := a.CallTool(context.Background(), domain.Actor{UserID: string(ownerUID)}, "get_artefact", json.RawMessage(`{"artefact_id":"`+string(ownerUID)+`"}`))
	require.True(t, res.IsError)
	assert.NotContains(t, res.Content[0].Text, "secret_table")
	assert.Contains(t, res.Content[0].Text, "internal server error")
}
