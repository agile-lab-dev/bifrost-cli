// Turns one line of the launcher's ANSI output into HTML on a character grid.
// Block and box characters are drawn as SVG, so the logo and the borders do not
// depend on the glyphs of a font.

const indexed: Record<number, string> = {
  28: 'var(--term-ok)',
  196: 'var(--term-error)',
  208: 'var(--term-warn)',
  238: 'var(--term-faint)',
  240: 'var(--term-border)',
  241: 'var(--term-dim)',
  250: 'var(--term-text)',
};

// Quadrants as bits: top left 1, top right 2, bottom left 4, bottom right 8.
const blocks: Record<string, number> = {
  '▘': 1, '▝': 2, '▀': 3, '▖': 4, '▌': 5, '▞': 6, '▛': 7, '▗': 8,
  '▚': 9, '▐': 10, '▜': 11, '▄': 12, '▙': 13, '▟': 14, '█': 15,
};

const boxes: Record<string, string> = {
  '─': 'M0 10H10', '│': 'M5 0V20', '═': 'M0 8H10M0 12H10', '║': 'M3 0V20M7 0V20',
  '╔': 'M10 8H3V20M10 12H7V20', '╗': 'M0 8H7V20M0 12H3V20',
  '╚': 'M3 0V12H10M7 0V8H10', '╝': 'M7 0V12H0M3 0V8H0',
  '╭': 'M10 10Q5 10 5 15V20', '╮': 'M0 10Q5 10 5 15V20',
  '╰': 'M5 0V5Q5 10 10 10', '╯': 'M5 0V5Q5 10 0 10',
};

export const spinnerFrames = '⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏';

// The text of a line, without its colours.
export const plain = (line: string) => line.replace(/\x1b\[[0-9;]*m/g, '');

// The highlighted row or link of a screen, without its frame. The dot of the
// gateway check is not the cursor.
export function spokenRow(lines: string[]): string {
  const cursor = /●(?! (connected|rejected|unreachable|checking))/;
  const line = lines.map(plain).find((line) => cursor.test(line));
  if (!line) return '';
  const row = line.slice(line.search(cursor) + 1).replaceAll('│', '').trim();
  // Links share a line, three spaces apart.
  const link = /Report issue|Star$/.test(row) ? row.split(/ {3,}/)[0] : row;
  return link.replace(/\s+/g, ' ');
}

const escapes: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;' };

function svg(body: string): string {
  return `<svg class="cell" viewBox="0 0 10 20" preserveAspectRatio="none" aria-hidden="true">${body}</svg>`;
}

function cell(char: string): string {
  const bits = blocks[char];
  if (bits) {
    const quads = [[0, 0], [5, 0], [0, 10], [5, 10]]
      .map(([x, y], i) => (bits & (1 << i) ? `<rect x="${x}" y="${y}" width="5.1" height="10.1"/>` : ''))
      .join('');
    return svg(quads);
  }
  if (boxes[char]) return svg(`<path d="${boxes[char]}"/>`);
  if (spinnerFrames.includes(char)) return `<span class="ch spin">${char}</span>`;
  if (char.charCodeAt(0) > 126) return `<span class="ch">${char}</span>`;
  return escapes[char] ?? char;
}

export function lineToHtml(line: string): string {
  let fg = '';
  let bg = '';
  let bold = false;
  let strike = false;
  let reverse = false; // the cursor of a text input
  let html = '';
  // Odd entries are the parameters of an SGR sequence.
  line.split(/\x1b\[([0-9;]*)m/).forEach((part, index) => {
    if (index % 2 === 1) {
      const codes = part.split(';').map(Number);
      for (let i = 0; i < codes.length; i++) {
        const code = codes[i];
        if (code === 0) [fg, bg, bold, strike, reverse] = ['', '', false, false, false];
        else if (code === 7) reverse = true;
        else if (code === 1) bold = true;
        else if (code === 9) strike = true;
        else if (code === 39) fg = '';
        else if (code === 49) bg = '';
        else if (code === 38 || code === 48) {
          let color: string;
          if (codes[i + 1] === 5) {
            color = indexed[codes[i + 2]];
            if (!color) throw new Error(`no colour for ${codes[i + 2]}`);
            i += 2;
          } else {
            color = `rgb(${codes.slice(i + 2, i + 5).join(',')})`;
            i += 4;
          }
          if (code === 38) fg = color;
          else bg = color;
        } else throw new Error(`cannot draw SGR ${code}`);
      }
      return;
    }
    if (!part) return;
    const [color, background] = reverse ? [bg || 'var(--term-bg)', fg || 'var(--term-text)'] : [fg, bg];
    const style =
      (color && `color:${color};`) + (background && `background:${background};`) +
      (bold ? 'font-weight:700;' : '') + (strike ? 'text-decoration:line-through;' : '');
    const text = Array.from(part, cell).join('');
    html += style ? `<span style="${style}">${text}</span>` : text;
  });
  return html;
}
