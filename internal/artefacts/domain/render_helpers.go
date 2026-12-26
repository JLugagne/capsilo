package domain

import (
	"bytes"
	"encoding/json"
	"html"
	"strings"
)

// PresentationDeck is the canonical JSON schema for kind="presentation" (slides.json).
type PresentationDeck struct {
	Theme  string              `json:"theme"`
	Slides []PresentationSlide `json:"slides"`
}

type PresentationSlide struct {
	ID        string `json:"id"`
	Layout    string `json:"layout"` // "title", "content", "two-column", "quote", "image"
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle,omitempty"`
	BodyHTML  string `json:"bodyHtml,omitempty"`
	RightHTML string `json:"rightHtml,omitempty"`
	ImageURL  string `json:"imageUrl,omitempty"`
	Notes     string `json:"notes,omitempty"`
}

// EnsureKindRenderedFiles synthesizes a clean standalone index.html when a document
// or presentation artefact is created/updated with only its structured source file
// (document.html or slides.json), e.g. from MCP or API clients.
func EnsureKindRenderedFiles(kind ArtefactKind, title string, files []ArtefactFile) []ArtefactFile {
	if kind == KindCode {
		return files
	}
	var (
		hasIndex   bool
		docHTML    []byte
		slidesJSON []byte
	)
	for _, f := range files {
		p := strings.TrimSpace(f.Path)
		switch p {
		case "index.html":
			hasIndex = true
		case "document.html":
			docHTML = f.Content
		case "slides.json":
			slidesJSON = f.Content
		}
	}
	if hasIndex {
		return files
	}
	switch kind {
	case KindDocument:
		if docHTML != nil {
			out := append([]ArtefactFile(nil), files...)
			out = append(out, ArtefactFile{
				Path:     "index.html",
				MIMEType: "text/html",
				Content:  BuildDocumentHTML(title, string(docHTML)),
			})
			return out
		}
	case KindPresentation:
		if slidesJSON != nil {
			out := append([]ArtefactFile(nil), files...)
			out = append(out, ArtefactFile{
				Path:     "index.html",
				MIMEType: "text/html",
				Content:  BuildPresentationHTML(title, slidesJSON),
			})
			return out
		}
	}
	return files
}

// BuildDocumentHTML wraps semantic rich document HTML into a clean printable A4 page.
func BuildDocumentHTML(title, bodyHTML string) []byte {
	var b bytes.Buffer
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(`</title><style>
*{box-sizing:border-box}
body{margin:0;background:#f4f4f6;color:#18181b;font-family:system-ui,-apple-system,'Segoe UI',Roboto,sans-serif;line-height:1.68;padding:32px 16px}
.page{max-width:820px;margin:0 auto;background:#fff;padding:56px 64px;border-radius:10px;box-shadow:0 6px 28px rgba(0,0,0,.07)}
h1{font-size:2em;margin:0 0 .5em;letter-spacing:-.02em;color:#09090b}
h2{font-size:1.45em;margin:1.4em 0 .45em;border-bottom:1px solid #e4e4e7;padding-bottom:.25em}
h3{font-size:1.15em;margin:1.2em 0 .35em}
p{margin:.6em 0}
ul,ol{padding-left:1.5em;margin:.6em 0}
blockquote{margin:1em 0;padding:.6em 1em;border-left:4px solid #6366f1;background:#f8fafc;color:#3f3f46;border-radius:0 6px 6px 0}
pre{background:#0f172a;color:#e2e8f0;padding:14px 16px;border-radius:8px;overflow:auto;font-size:.9em}
code{background:#f1f5f9;padding:2px 5px;border-radius:4px;font-family:ui-monospace,monospace;font-size:.9em}
pre code{background:transparent;padding:0}
table{width:100%;border-collapse:collapse;margin:1em 0}
th,td{border:1px solid #d4d4d8;padding:8px 12px;text-align:left}
th{background:#f4f4f5;font-weight:600}
img{max-width:100%;height:auto;border-radius:6px}
hr{border:0;border-top:1px solid #e4e4e7;margin:1.6em 0}
@media print{body{background:#fff;padding:0}.page{box-shadow:none;padding:0;max-width:none}}
</style></head><body><article class="page">`)
	b.WriteString(bodyHTML)
	b.WriteString(`</article></body></html>`)
	return b.Bytes()
}

// BuildPresentationHTML builds a self-contained interactive 16:9 HTML slide deck player from slides.json.
func BuildPresentationHTML(title string, slidesJSON []byte) []byte {
	deck := DecodePresentationDeck(title, slidesJSON)
	safeJSON, _ := json.Marshal(deck)
	// Prevent closing </script> injection inside inline JSON data.
	safeJSONStr := strings.ReplaceAll(string(safeJSON), "</", `<\/`)

	var b bytes.Buffer
	b.WriteString(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>`)
	b.WriteString(html.EscapeString(title))
	b.WriteString(`</title><style>
*{box-sizing:border-box}
:root{--bg:#09090b;--slide-bg:#11131a;--text:#f4f4f5;--muted:#a1a1aa;--accent:#6366f1;--border:rgba(255,255,255,.1)}
body[data-theme="light"]{--bg:#e4e4e7;--slide-bg:#ffffff;--text:#18181b;--muted:#52525b;--accent:#4f46e5;--border:#e4e4e7}
body[data-theme="emerald"]{--bg:#052e16;--slide-bg:#064e3b;--text:#ecfdf5;--muted:#a7f3d0;--accent:#34d399;--border:rgba(255,255,255,.14)}
body[data-theme="slate"]{--bg:#0f172a;--slide-bg:#1e293b;--text:#f8fafc;--muted:#94a3b8;--accent:#38bdf8;--border:rgba(255,255,255,.12)}
html,body{margin:0;height:100%;background:var(--bg);color:var(--text);font-family:system-ui,-apple-system,'Segoe UI',sans-serif;overflow:hidden}
.stage{height:100%;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:20px 24px 64px}
.slide{width:min(96vw,1200px);aspect-ratio:16/9;max-height:calc(100vh - 96px);background:var(--slide-bg);border:1px solid var(--border);border-radius:16px;padding:56px 68px;box-shadow:0 24px 64px rgba(0,0,0,.45);display:flex;flex-direction:column;justify-content:center;overflow:auto}
.slide.layout-title{align-items:center;text-align:center}
.slide h1{margin:0 0 18px;font-size:clamp(28px,4vw,52px);line-height:1.12;letter-spacing:-.03em}
.slide .subtitle{font-size:clamp(16px,2vw,24px);color:var(--muted);max-width:80%}
.slide .content{font-size:clamp(15px,1.7vw,22px);line-height:1.6}
.slide .content ul,.slide .content ol{padding-left:1.3em}
.slide .content li{margin:.4em 0}
.slide .two-col{display:grid;grid-template-columns:1fr 1fr;gap:36px;align-items:start}
.slide blockquote{font-size:clamp(20px,2.8vw,36px);font-style:italic;border-left:5px solid var(--accent);padding-left:24px;margin:0;line-height:1.35}
.slide img{max-width:100%;max-height:46vh;object-fit:contain;border-radius:10px}
.controls{position:fixed;bottom:14px;left:50%;transform:translateX(-50%);display:flex;align-items:center;gap:8px;background:rgba(15,15,20,.85);backdrop-filter:blur(10px);border:1px solid var(--border);border-radius:999px;padding:6px 12px;color:#fff;font-size:13px}
.controls button{background:transparent;border:1px solid rgba(255,255,255,.15);color:#fff;border-radius:999px;padding:4px 11px;cursor:pointer;font-size:12px}
.controls button:hover{background:rgba(255,255,255,.12)}
.notes{position:fixed;bottom:64px;right:20px;width:min(380px,90vw);max-height:32vh;overflow:auto;background:rgba(15,15,20,.94);color:#e4e4e7;border:1px solid var(--border);border-radius:12px;padding:12px 14px;font-size:13px;display:none}
.notes.open{display:block}
.print-all{display:none}
.print-all .slide{margin:0 auto 16px;max-height:none}
@media print{html,body{overflow:visible;height:auto;background:#fff}.stage,.controls,.notes{display:none!important}.print-all{display:block}.print-slide{page-break-after:always;width:100%;aspect-ratio:16/9;padding:40px;border:1px solid #e4e4e7;margin-bottom:16px}}
</style></head><body>
<div class="stage"><div id="slide" class="slide"></div></div>
<div id="notes" class="notes"></div>
<div class="controls">
  <button id="prev">←</button>
  <span id="counter">1 / 1</span>
  <button id="next">→</button>
  <button id="toggleNotes">Notes (N)</button>
  <button id="fullscreen">Fullscreen (F)</button>
  <button id="printBtn">PDF</button>
</div>
<div id="printAll" class="print-all"></div>
<script id="deck-data" type="application/json">`)
	b.WriteString(safeJSONStr)
	b.WriteString(`</script><script>
(function(){
  const deck = JSON.parse(document.getElementById('deck-data').textContent || '{"theme":"midnight","slides":[]}');
  const slides = deck.slides && deck.slides.length ? deck.slides : [{layout:'title',title:'Presentation'}];
  document.body.setAttribute('data-theme', deck.theme || 'midnight');
  let idx = 0;
  function esc(s){return String(s||'').replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));}
  function renderSlideHTML(s){
    const l = s.layout || 'content';
    if (l === 'title') return '<h1>'+esc(s.title)+'</h1>'+(s.subtitle?'<div class="subtitle">'+esc(s.subtitle)+'</div>':'')+(s.bodyHtml?'<div class="content" style="margin-top:20px">'+s.bodyHtml+'</div>':'');
    if (l === 'quote') return '<blockquote>'+(s.bodyHtml||esc(s.title))+'</blockquote>'+(s.subtitle?'<div class="subtitle" style="margin-top:18px">— '+esc(s.subtitle)+'</div>':'');
    if (l === 'two-column') return (s.title?'<h1>'+esc(s.title)+'</h1>':'')+'<div class="two-col"><div class="content">'+(s.bodyHtml||'')+'</div><div class="content">'+(s.rightHtml||'')+'</div></div>';
    if (l === 'image') return (s.title?'<h1>'+esc(s.title)+'</h1>':'')+'<div class="two-col"><div class="content">'+(s.bodyHtml||'')+'</div><div style="text-align:center">'+(s.imageUrl?'<img src="'+esc(s.imageUrl)+'" alt="">':'')+'</div></div>';
    return (s.title?'<h1>'+esc(s.title)+'</h1>':'')+(s.subtitle?'<div class="subtitle" style="margin-bottom:14px">'+esc(s.subtitle)+'</div>':'')+'<div class="content">'+(s.bodyHtml||'')+'</div>';
  }
  function show(i){
    idx = Math.max(0, Math.min(slides.length - 1, i));
    const s = slides[idx];
    const el = document.getElementById('slide');
    el.className = 'slide layout-' + (s.layout || 'content');
    el.innerHTML = renderSlideHTML(s);
    document.getElementById('counter').textContent = (idx + 1) + ' / ' + slides.length;
    document.getElementById('notes').textContent = s.notes ? 'Notes: ' + s.notes : 'No notes for this slide.';
  }
  document.getElementById('printAll').innerHTML = slides.map(s => '<section class="slide print-slide layout-' + esc(s.layout || 'content') + '" data-notes="' + esc(s.notes) + '">' + renderSlideHTML(s) + '</section>').join('');
  document.getElementById('prev').onclick = () => show(idx - 1);
  document.getElementById('next').onclick = () => show(idx + 1);
  document.getElementById('toggleNotes').onclick = () => document.getElementById('notes').classList.toggle('open');
  document.getElementById('fullscreen').onclick = () => { if (!document.fullscreenElement) document.documentElement.requestFullscreen?.(); else document.exitFullscreen?.(); };
  document.getElementById('printBtn').onclick = (e) => {
    const btn = e.currentTarget;
    const sdk = window.__artefact;
    if (!sdk || typeof sdk.export !== 'function') { btn.textContent = 'Use Export in the toolbar'; return; }
    btn.disabled = true;
    sdk.export('pdf').then(() => { btn.textContent = 'PDF'; }, (err) => {
      btn.textContent = err && err.code === 'SIGN_IN_REQUIRED' ? 'Sign in to export' : 'Export failed';
      setTimeout(() => { btn.textContent = 'PDF'; }, 4000);
    }).finally(() => { btn.disabled = false; });
  };
  window.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowRight' || e.key === ' ' || e.key === 'PageDown') { e.preventDefault(); show(idx + 1); }
    else if (e.key === 'ArrowLeft' || e.key === 'PageUp') { e.preventDefault(); show(idx - 1); }
    else if (e.key.toLowerCase() === 'f') document.getElementById('fullscreen').click();
    else if (e.key.toLowerCase() === 'n') document.getElementById('toggleNotes').click();
  });
  show(0);
})();
</script></body></html>`)
	return b.Bytes()
}
