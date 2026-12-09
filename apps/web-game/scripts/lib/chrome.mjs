/**
 * Where the browser scripts find Chrome: CHROME_PATH if set, otherwise the usual install
 * locations on macOS and Linux. Throws with a hint when none exists.
 */
import fs from 'node:fs';

const CANDIDATES = [
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  '/usr/bin/google-chrome',
  '/usr/bin/google-chrome-stable',
  '/usr/bin/chromium',
  '/usr/bin/chromium-browser',
];

export function findChrome() {
  if (process.env.CHROME_PATH) return process.env.CHROME_PATH;
  const found = CANDIDATES.find((p) => fs.existsSync(p));
  if (!found) throw new Error(`Chrome not found in ${CANDIDATES.join(', ')}; set CHROME_PATH`);
  return found;
}
