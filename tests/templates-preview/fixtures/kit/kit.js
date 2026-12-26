import { user, displayName, confirm, toast, onTheme, palette } from 'oa-ui';

const me = await user();
document.getElementById('who').textContent = displayName(me) + ' · ' + me.role;

document.getElementById('ask').addEventListener('click', async () => {
  const ok = await confirm({ title: 'Delete this decision?', message: 'This cannot be undone.', confirmLabel: 'Delete', danger: true });
  document.getElementById('answer').textContent = ok ? 'confirmed' : 'cancelled';
});
document.getElementById('toast').addEventListener('click', () => toast('Saved', { tone: 'ok' }));

onTheme((t) => {
  document.body.dataset.themeSeen = t;
  document.body.dataset.series1 = palette()[0];
});
