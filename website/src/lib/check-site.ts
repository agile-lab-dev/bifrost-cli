// Checks what the other build steps let through: the links written in components,
// which the link validator does not see, the syntax of the diagrams, which only
// the browser draws, and the markup the diagram script reads.
import type { AstroIntegration } from 'astro';
import mermaid from 'mermaid';
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const origin = 'http://site.invalid'; // stands for the site's own host

// The text of a diagram, read as the script in Footer.astro reads it.
function source(block: string): string {
  const names: Record<string, string> = { lt: '<', gt: '>', quot: '"', amp: '&' };
  return block
    .split(/<div class="ec-line[^"]*">/)
    .slice(1)
    .map((line) => line.replace(/<[^>]*>/g, '').replace(/\n$/, ''))
    .join('\n')
    .replace(/&(?:#x([0-9a-f]+)|#(\d+)|(lt|gt|quot|amp));/gi, (_, hex, decimal, name) =>
      name ? names[name] : String.fromCodePoint(hex ? parseInt(hex, 16) : Number(decimal)),
    );
}

// The diagrams the built page holds. A parsed one can still fail to draw.
async function checkDiagrams(page: string, html: string, problems: Set<string>) {
  for (const [, language, block] of html.matchAll(/<pre data-language="(mermaid)"[^>]*>([\s\S]*?)<\/pre>/gi)) {
    if (language !== 'mermaid') problems.add(`${page}: write the fence as mermaid, not ${language}`);
    else if (!block.includes('class="ec-line')) problems.add(`${page}: the diagram script cannot read its mermaid block`);
    else {
      try {
        await mermaid.parse(source(block));
      } catch (error) {
        problems.add(`${page}: invalid mermaid diagram: ${(error as Error).message}`);
      }
    }
  }
}

export default function checkSite(): AstroIntegration {
  let base = '';
  return {
    name: 'check-site',
    hooks: {
      'astro:config:done': ({ config }) => {
        base = config.base.replace(/\/$/, '');
      },
      'astro:build:done': async ({ dir }) => {
        const root = fileURLToPath(dir);
        const pages = readdirSync(root, { recursive: true, encoding: 'utf8' }).filter((file) => file.endsWith('.html'));
        const problems = new Set<string>();
        for (const page of pages) {
          const html = readFileSync(join(root, page), 'utf8');
          await checkDiagrams(page, html, problems);
          const from = `${origin}${base}/${page.replaceAll('\\', '/').replace(/index\.html$/, '')}`;
          for (const [, href] of html.matchAll(/<a\s(?:[^>]*?\s)?href="([^"]*)"/g)) {
            const url = new URL(href.replaceAll('&#38;', '&').replaceAll('&amp;', '&'), from);
            if (url.origin !== origin) continue;
            const inside = url.pathname === base || url.pathname.startsWith(`${base}/`);
            let target = join(root, decodeURIComponent(url.pathname.slice(base.length)));
            if (existsSync(target) && statSync(target).isDirectory()) target = join(target, 'index.html');
            const hash = decodeURIComponent(url.hash.slice(1));
            if (!inside || !existsSync(target)) problems.add(`${page}: ${href} leads nowhere`);
            else if (hash && !readFileSync(target, 'utf8').includes(`id="${hash}"`)) problems.add(`${page}: ${href} has no such anchor`);
          }
        }
        if (problems.size) throw new Error([...problems].join('\n'));
      },
    },
  };
}
