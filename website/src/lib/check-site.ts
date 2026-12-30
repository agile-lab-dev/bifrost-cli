// Checks what only the built site shows: the links written in components, which
// the link validator does not see, and the markup the diagram script reads.
import type { AstroIntegration } from 'astro';
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const origin = 'http://site.invalid'; // stands for the site's own host

export default function checkSite(): AstroIntegration {
  let base = '';
  return {
    name: 'check-site',
    hooks: {
      'astro:config:done': ({ config }) => {
        base = config.base.replace(/\/$/, '');
      },
      'astro:build:done': ({ dir }) => {
        const root = fileURLToPath(dir);
        const pages = readdirSync(root, { recursive: true, encoding: 'utf8' }).filter((file) => file.endsWith('.html'));
        const problems = new Set<string>();
        for (const page of pages) {
          const html = readFileSync(join(root, page), 'utf8');
          for (const [block] of html.matchAll(/<pre data-language="mermaid"[\s\S]*?<\/pre>/g)) {
            if (!block.includes('class="ec-line"')) problems.add(`${page}: the diagram script cannot read its mermaid block`);
          }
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
