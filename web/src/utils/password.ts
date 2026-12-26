/**
 * Unambiguous alphabet for generated link passwords: no 0/O/o, 1/l/I, so a password
 * read aloud or copied by hand survives.
 */
export const PASSWORD_ALPHABET = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789';
export const MIN_PASSWORD_LENGTH = 10;
export const MAX_PASSWORD_LENGTH = 128;
export const GENERATED_PASSWORD_LENGTH = 24;

/**
 * Returns a random password from crypto.getRandomValues, using rejection sampling so
 * every character of PASSWORD_ALPHABET is equally likely (about 5.8 bits each).
 */
export function generatePassword(length = GENERATED_PASSWORD_LENGTH): string {
  const n = PASSWORD_ALPHABET.length;
  const limit = 256 - (256 % n);
  const out: string[] = [];
  const buf = new Uint8Array(64);
  while (out.length < length) {
    window.crypto.getRandomValues(buf);
    for (const b of buf) {
      if (b < limit) out.push(PASSWORD_ALPHABET[b % n]);
      if (out.length === length) break;
    }
  }
  return out.join('');
}

/** Mirrors the server rule: 10 to 128 characters, no control characters. */
export function passwordProblem(pw: string): string | null {
  const len = Array.from(pw).length;
  if (len < MIN_PASSWORD_LENGTH) return `At least ${MIN_PASSWORD_LENGTH} characters`;
  if (len > MAX_PASSWORD_LENGTH) return `At most ${MAX_PASSWORD_LENGTH} characters`;
  if (/[\u0000-\u001f\u007f-\u009f]/.test(pw)) return 'No control characters';
  return null;
}
