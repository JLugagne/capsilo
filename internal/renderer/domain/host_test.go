package domain_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestInjectRuntimeScriptEscapesAssetToken(t *testing.T) {
	artID := uuid.NewString()
	in := []byte(`<html><head><link rel="stylesheet" href="/app.css"></head><body></body></html>`)

	t.Run("escapes HTML metacharacters in AssetToken", func(t *testing.T) {
		out := string(domain.InjectRuntimeScript(in, domain.RuntimeInjection{
			ArtefactID: artID,
			AssetToken: `tok"><script>&`,
			Version:    1,
			AppOrigin:  "https://app.example.com",
			CDNOrigin:  "https://cdn.u.example.net",
		}))

		assert.Contains(t, out, `<base href="/t/tok&#34;&gt;&lt;script&gt;&amp;/">`)
		assert.Contains(t, out, `href="/t/tok&#34;&gt;&lt;script&gt;&amp;/app.css"`)
		assert.Contains(t, out, `data-oa-base="/t/tok&#34;&gt;&lt;script&gt;&amp;"`)
		assert.NotContains(t, out, `<script>&`)
	})

	t.Run("preserves exact output for normal AssetToken and PageDir", func(t *testing.T) {
		out := string(domain.InjectRuntimeScript(in, domain.RuntimeInjection{
			ArtefactID: artID,
			AssetToken: "AbCd_1234-xyz",
			Version:    2,
			AppOrigin:  "https://app.example.com",
			CDNOrigin:  "https://cdn.u.example.net",
			PageDir:    "pages/intro-1",
		}))

		assert.Contains(t, out, `<base href="/t/AbCd_1234-xyz/pages/intro-1/">`)
		assert.Contains(t, out, `href="/t/AbCd_1234-xyz/pages/intro-1/app.css"`)
		assert.Contains(t, out, `data-oa-base="/t/AbCd_1234-xyz"`)
	})
}
