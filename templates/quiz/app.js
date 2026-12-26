import { h, svg, user, canEdit, act, confirm, plural, deferWhileEditing, debounce } from 'oa-ui';

const KEY = 'oa-quiz-progress';
const SAMPLE = {
  cards: [
    { front: 'What does MVP stand for?', back: 'Minimum viable product: the smallest version of a product that lets a team learn from real users.' },
    { front: 'What is a sprint?', back: 'A fixed, short period (usually one to four weeks) in which a team completes a planned set of work.' },
    { front: 'What is churn?', back: 'The share of customers who stop using a product over a given period.' },
    { front: 'What does a roadmap communicate?', back: 'The direction and priorities of a product over time, not a fixed list of delivery dates.' },
  ],
  questions: [
    { question: 'Which metric tells you how many users come back after their first week?', choices: ['Retention', 'Conversion', 'Latency', 'Throughput'], answer: 0 },
    { question: 'A bug blocks every customer from signing in. What is its priority?', choices: ['Low, fix it next quarter', 'Critical, fix it now', 'Medium, batch it with other fixes'], answer: 1 },
    { question: 'Which practice shortens the feedback loop on code changes?', choices: ['Releasing once a year', 'Small, frequent pull requests', 'Skipping reviews', 'Writing code in one large branch'], answer: 1 },
  ],
  checklist: [
    { text: 'Read the team handbook' },
    { text: 'Set up your development environment' },
    { text: 'Meet your onboarding buddy' },
    { text: 'Ship a small first change' },
  ],
};
const TABS = [['cards', 'Flashcards'], ['quiz', 'Quiz'], ['onboarding', 'Onboarding']];
const COLLECTION = { cards: 'cards', questions: 'questions', checklist: 'checklist' };

const view = document.getElementById('view');
const me = await user();
const editor = canEdit(me);
let data = { cards: [], questions: [], checklist: [] };
let real = { cards: false, questions: false, checklist: false };
let tab = 'cards';
let cardIdx = 0;
let flipped = false;
let qIdx = 0;
let picked = -1;
let answers = [];
let quizSig = '';
let checked = {};

try { checked = JSON.parse(localStorage.getItem(KEY) || '{}') || {}; } catch (_) { checked = {}; }
const saveChecked = () => { try { localStorage.setItem(KEY, JSON.stringify(checked)); } catch (_) { /* storage unavailable */ } };

const newId = (p) => p + '-' + Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
const str = (v, max) => String(v == null ? '' : v).slice(0, max || 2000);
const orderOf = (a, b) => (a.data.order || 0) - (b.data.order || 0);

const icon = (kind) => svg('svg', { viewBox: '0 0 20 20', fill: 'none', stroke: 'currentColor', 'stroke-width': '2.2', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' },
  kind === 'ok' ? svg('path', { d: 'M4 10.5l4 4 8-9' }) : svg('path', { d: 'M5 5l10 10M15 5L5 15' }));

async function fetchAll(collection) {
  try {
    const res = await window.artefactDB.query(collection, { limit: 200 });
    return (res.items || []).filter((d) => d.data && typeof d.data === 'object').sort(orderOf);
  } catch (_) { return []; }
}

const sampleDocs = (key) => SAMPLE[key].map((s, i) => ({ id: 'sample-' + (i + 1), version: 0, data: Object.assign({ order: i + 1 }, s) }));
const isSample = (key) => !real[key];
const anySample = () => Object.keys(real).some(isSample);

async function load() {
  const cards = await fetchAll('cards');
  const questions = (await fetchAll('questions')).filter((q) => Array.isArray(q.data.choices) && q.data.choices.length >= 2);
  const checklist = await fetchAll('checklist');
  real = { cards: cards.length > 0, questions: questions.length > 0, checklist: checklist.length > 0 };
  data = {
    cards: real.cards ? cards : sampleDocs('cards'),
    questions: real.questions ? questions : sampleDocs('questions'),
    checklist: real.checklist ? checklist : sampleDocs('checklist'),
  };
  const sig = data.questions.map((q) => q.id).join('|');
  if (sig !== quizSig) { quizSig = sig; qIdx = 0; picked = -1; answers = []; }
  cardIdx = Math.min(cardIdx, Math.max(0, data.cards.length - 1));
  request();
}

async function keepSample(key) {
  const r = await act(async () => {
    for (const [i, s] of SAMPLE[key].entries()) await window.artefactDB.put(COLLECTION[key], 'sample-' + (i + 1), Object.assign({ order: i + 1 }, s));
  }, { success: 'Sample saved, you can now edit it', onConflict: load });
  if (r.ok) await load();
}

async function removeDoc(collection, id, title) {
  if (!await confirm({ title, message: 'It will be removed for everyone.', confirmLabel: 'Remove', danger: true })) return;
  const r = await act(() => window.artefactDB.delete(collection, id), { success: 'Removed' });
  if (r.ok) await load();
}

function sampleNote(key, noun) {
  if (!isSample(key)) return null;
  return h('div', { class: 'oa-stack oa-stack--sm' },
    h('div', { class: 'oa-row' }, h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample'), h('span', { class: 'oa-muted oa-small' }, 'Example ' + noun + ' to show how this reads')),
    editor ? h('div', { class: 'oa-callout oa-edit-only' }, h('div', { class: 'oa-stack oa-stack--sm' },
      h('span', null, 'Everyone sees these examples until you add your own in the Edit tab.'),
      h('div', { class: 'oa-row' }, h('button', { type: 'button', class: 'oa-btn--primary oa-btn--sm', onclick: () => keepSample(key) }, 'Keep this sample')))) : null);
}

function cardsView() {
  const cards = data.cards;
  const c = cards[cardIdx];
  const step = (d) => { cardIdx = (cardIdx + cards.length + d) % cards.length; flipped = false; render(); };
  return [
    sampleNote('cards', 'flashcards'),
    h('button', { id: 'card', type: 'button', class: 'quiz-flash' + (flipped ? ' is-back' : ''), 'aria-live': 'polite', onclick: () => { flipped = !flipped; render(); } },
      h('span', null, h('span', { class: 'quiz-flash__side' }, flipped ? 'Answer' : 'Question'), flipped ? str(c.data.back, 600) : str(c.data.front, 600))),
    h('div', { class: 'oa-row oa-row--between quiz-nav' },
      h('button', { type: 'button', onclick: () => step(-1) }, 'Previous'),
      h('span', { class: 'oa-muted oa-small oa-num' }, (cardIdx + 1) + ' of ' + cards.length + ' · tap the card to flip it'),
      h('button', { type: 'button', onclick: () => step(1) }, 'Next')),
    editor && !isSample('cards') ? h('div', { class: 'oa-row oa-edit-only' },
      h('button', { type: 'button', class: 'oa-btn--danger oa-btn--sm', onclick: () => removeDoc('cards', c.id, 'Remove this flashcard?') }, 'Remove card')) : null,
  ];
}

function quizView() {
  const qs = data.questions;
  const note = sampleNote('questions', 'questions');
  if (qIdx >= qs.length) {
    const score = answers.filter((a, i) => a === Number(qs[i].data.answer)).length;
    const pct = Math.round((score / qs.length) * 100);
    const missed = qs.map((q, i) => ({ q, i })).filter(({ q, i }) => answers[i] !== (Number(q.data.answer) || 0));
    return [note, h('div', { class: 'oa-card quiz-score' },
      h('span', { class: 'oa-eyebrow' }, 'Quiz complete'),
      h('h2', { id: 'result' }, 'Score: ' + score + ' / ' + qs.length),
      h('div', { class: 'oa-progress ' + (pct >= 70 ? 'oa-progress--ok' : ''), style: { '--oa-value': pct, width: '100%' }, role: 'img', 'aria-label': pct + ' percent correct' }, h('span')),
      h('p', { class: 'oa-muted' }, pct === 100 ? 'Perfect score. Well done!' : pct >= 70 ? pct + '% correct. Solid result.' : pct + '% correct. Review the questions below and try again.'),
      missed.length ? h('ul', { class: 'quiz-missed' }, missed.map(({ q }) => h('li', null,
        h('strong', null, str(q.data.question, 400)), h('div', { class: 'oa-muted oa-small' }, 'Correct answer: ' + str(q.data.choices[Number(q.data.answer) || 0], 200))))) : null,
      h('button', { type: 'button', class: 'oa-btn--primary', onclick: () => { qIdx = 0; picked = -1; answers = []; render(); } }, 'Restart quiz'))];
  }
  const q = qs[qIdx];
  const answer = Math.min(q.data.choices.length - 1, Math.max(0, Number(q.data.answer) || 0));
  const done = picked >= 0;
  const pick = (i) => { if (done) return; picked = i; answers[qIdx] = i; render(); };
  const choices = q.data.choices.slice(0, 8).map((c, i) => {
    const state = done ? (i === answer ? 'good' : i === picked ? 'bad' : '') : '';
    return h('button', { type: 'button', class: 'choice' + (state ? ' ' + state : ''), 'aria-disabled': done ? 'true' : null, 'aria-pressed': done ? String(i === picked) : null, onclick: () => pick(i) },
      h('span', { class: 'choice__key', 'aria-hidden': 'true' }, String.fromCharCode(65 + i)),
      h('span', null, str(c, 200)),
      state === 'good' ? h('span', { class: 'choice__state' }, icon('ok'), 'Correct') : state === 'bad' ? h('span', { class: 'choice__state' }, icon('no'), 'Your answer') : null);
  });
  return [note, h('div', { class: 'oa-card quiz-q' },
    h('div', { class: 'oa-stack oa-stack--sm' },
      h('div', { class: 'oa-row oa-row--between' }, h('span', { class: 'oa-eyebrow' }, 'Question ' + (qIdx + 1) + ' of ' + qs.length), h('span', { class: 'oa-muted oa-small oa-num' }, plural(answers.filter((a, i) => i < qIdx && a === Number(qs[i].data.answer)).length, 'point'))),
      h('div', { class: 'oa-progress', style: { '--oa-value': Math.round((qIdx / qs.length) * 100) }, role: 'img', 'aria-label': 'Progress' }, h('span'))),
    h('h2', null, str(q.data.question, 400)),
    h('div', { class: 'quiz-choices' }, choices),
    done ? h('p', { class: 'quiz-feedback', role: 'status' }, picked === answer ? 'Correct!' : 'Not quite. The correct answer is ' + String.fromCharCode(65 + answer) + '.') : null,
    h('div', { class: 'oa-row oa-row--between quiz-nav' },
      editor && !isSample('questions') ? h('button', { type: 'button', class: 'oa-btn--danger oa-btn--sm oa-edit-only', onclick: () => removeDoc('questions', q.id, 'Remove this question?') }, 'Remove question') : h('span'),
      done ? h('button', { type: 'button', class: 'oa-btn--primary', onclick: () => { qIdx++; picked = -1; render(); } }, qIdx + 1 === qs.length ? 'Finish' : 'Next question') : null))];
}

function onboardingView() {
  const list = data.checklist;
  const done = list.filter((c) => checked[c.id]).length;
  const pct = Math.round((done / list.length) * 100);
  return [
    sampleNote('checklist', 'tasks'),
    h('div', { class: 'oa-card oa-card--tight oa-stack oa-stack--sm' },
      h('div', { class: 'oa-row oa-row--between' }, h('strong', null, done === list.length ? 'All done!' : done + ' of ' + list.length + ' tasks done'), h('span', { class: 'oa-muted oa-small' }, 'Saved on this device')),
      h('div', { class: 'oa-progress ' + (done === list.length ? 'oa-progress--ok' : ''), style: { '--oa-value': pct }, role: 'img', 'aria-label': pct + ' percent done' }, h('span', { id: 'ob-fill' }))),
    h('div', { class: 'oa-card oa-card--flush' }, list.map((c) => {
      const box = h('input', { type: 'checkbox', id: 'ob-' + c.id, checked: !!checked[c.id] });
      box.addEventListener('change', () => { checked[c.id] = box.checked; saveChecked(); render(); });
      return h('div', { class: 'quiz-task' + (checked[c.id] ? ' is-done' : '') }, box,
        h('label', { for: 'ob-' + c.id }, h('span', null, str(c.data.text, 300))),
        editor && !isSample('checklist') ? h('button', { type: 'button', class: 'oa-btn--ghost oa-btn--sm oa-edit-only', 'aria-label': 'Remove task ' + str(c.data.text, 60), onclick: () => removeDoc('checklist', c.id, 'Remove this task?') }, 'Remove') : null);
    })),
  ];
}

function field(label, control, id) {
  return h('div', { class: 'oa-field' }, h('label', { for: id }, label), control);
}

function editView() {
  const f = h('input', { id: 'f-front', maxlength: '300', required: true, 'aria-label': 'Card front' });
  const b = h('input', { id: 'f-back', maxlength: '600', required: true, 'aria-label': 'Card back' });
  const q = h('input', { id: 'f-q', maxlength: '400', required: true, 'aria-label': 'Question' });
  const ch = h('textarea', { id: 'f-ch', rows: '4', maxlength: '1200', 'aria-label': 'Choices' });
  const ans = h('input', { id: 'f-ans', type: 'number', min: '1', max: '8', value: '1', 'aria-label': 'Correct choice number' });
  const t = h('input', { id: 'f-task', maxlength: '300', required: true, 'aria-label': 'Onboarding task' });
  const add = async (collection, prefix, payload, success, reset) => {
    const r = await act(() => window.artefactDB.put(collection, newId(prefix), Object.assign({ order: Date.now() }, payload)), { success });
    if (r.ok) { reset(); await load(); }
  };
  return [
    h('div', { class: 'oa-callout' }, 'Content you add here replaces the sample examples for everyone.'),
    h('form', { class: 'oa-card quiz-form', onsubmit: (e) => { e.preventDefault(); add('cards', 'c', { front: f.value.trim(), back: b.value.trim() }, 'Flashcard added', () => { f.value = ''; b.value = ''; }); } },
      h('h2', null, 'Flashcard'), field('Card front', f, 'f-front'), field('Card back', b, 'f-back'), h('div', null, h('button', { type: 'submit', class: 'oa-btn--primary' }, 'Add card'))),
    h('form', { class: 'oa-card quiz-form', onsubmit: (e) => {
      e.preventDefault();
      const choices = ch.value.split('\n').map((s) => s.trim()).filter(Boolean).slice(0, 8);
      if (choices.length < 2) { ch.setAttribute('aria-invalid', 'true'); ch.focus(); return; }
      ch.removeAttribute('aria-invalid');
      add('questions', 'q', { question: q.value.trim(), choices, answer: Math.max(0, Math.min(choices.length - 1, (Number(ans.value) || 1) - 1)) }, 'Question added', () => { q.value = ''; ch.value = ''; });
    } },
    h('h2', null, 'Quiz question'), field('Question', q, 'f-q'),
    h('div', { class: 'oa-field' }, h('label', { for: 'f-ch' }, 'Choices'), ch, h('span', { class: 'oa-hint' }, 'One choice per line, 2 to 8.')),
    field('Correct choice number', ans, 'f-ans'), h('div', null, h('button', { type: 'submit', class: 'oa-btn--primary' }, 'Add question'))),
    h('form', { class: 'oa-card quiz-form', onsubmit: (e) => { e.preventDefault(); add('checklist', 'k', { text: t.value.trim() }, 'Task added', () => { t.value = ''; }); } },
      h('h2', null, 'Onboarding checklist'), field('Onboarding task', t, 'f-task'), h('div', null, h('button', { type: 'submit', class: 'oa-btn--primary' }, 'Add task'))),
  ];
}

const tabsEl = document.getElementById('tabs');
const allTabs = editor ? TABS.concat([['edit', 'Edit']]) : TABS;

function render() {
  document.getElementById('count').textContent = plural(data.cards.length, 'flashcard') + ' · ' + plural(data.questions.length, 'question') + ' · ' + plural(data.checklist.length, 'task');
  document.getElementById('head-actions').replaceChildren(...(anySample() && !editor ? [h('span', { class: 'oa-badge oa-badge--accent' }, 'Sample')] : []));
  tabsEl.replaceChildren(...allTabs.map(([k, label]) => h('button', {
    id: 'tab-' + k, type: 'button', role: 'tab', class: k === 'edit' ? 'oa-edit-only' : null, 'aria-selected': String(k === tab), onclick: () => { tab = k; render(); },
  }, label)));
  const views = { cards: cardsView, quiz: quizView, onboarding: onboardingView, edit: editView };
  view.replaceChildren(...views[tab]().flat().filter(Boolean));
}

const request = deferWhileEditing(render, view);
await load();
const reload = debounce(load, 200);
for (const c of Object.values(COLLECTION)) window.artefactDB.subscribe(c, reload);
