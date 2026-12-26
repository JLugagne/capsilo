const name = document.getElementById('name');
const greeting = document.getElementById('greeting');

name.addEventListener('input', () => {
  const who = name.value.trim();
  greeting.textContent = who ? 'Hello, ' + who + '!' : 'Say hello to see JavaScript at work.';
});
