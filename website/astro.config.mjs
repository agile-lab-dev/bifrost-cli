import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import starlightLinksValidator from 'starlight-links-validator';
import checkSite from './src/lib/check-site';

const repository = 'https://github.com/agile-lab-dev/bifrost-cli';

export default defineConfig({
  site: 'https://agile-lab-dev.github.io',
  base: '/bifrost-cli',
  integrations: [
    starlight({
      title: 'Bifrost CLI',
      description: 'Coding agents and gateway management for Bifrost, by Agile Lab.',
      logo: {
        light: './src/assets/agilelab-light.png',
        dark: './src/assets/agilelab-dark.png',
        alt: 'Agile Lab',
      },
      favicon: '/favicon.svg',
      social: [{ icon: 'github', label: 'GitHub', href: repository }],
      editLink: { baseUrl: `${repository}/edit/main/website/` },
      lastUpdated: true,
      customCss: [
        '@fontsource/poppins/latin-400.css',
        '@fontsource/poppins/latin-ext-400.css',
        '@fontsource/poppins/latin-500.css',
        '@fontsource/poppins/latin-ext-500.css',
        '@fontsource/poppins/latin-600.css',
        '@fontsource/poppins/latin-ext-600.css',
        '@fontsource/poppins/latin-700.css',
        '@fontsource/poppins/latin-ext-700.css',
        '@fontsource/poppins/latin-800.css',
        '@fontsource/poppins/latin-ext-800.css',
        '@fontsource/cascadia-code/latin-400.css',
        '@fontsource/cascadia-code/latin-ext-400.css',
        '@fontsource/cascadia-code/latin-700.css',
        '@fontsource/cascadia-code/latin-ext-700.css',
        './src/styles/agilelab.css',
      ],
      components: { Footer: './src/components/Footer.astro', SiteTitle: './src/components/SiteTitle.astro' },
      plugins: [starlightLinksValidator()],
      sidebar: [
        { label: 'Start', items: ['start/getting-started', 'start/launcher'] },
        {
          label: 'Guides',
          items: [
            'guides/coding-agents',
            'guides/contexts',
            'guides/models-and-pricing',
            'guides/vscode',
            'guides/enterprise-sso',
            'guides/projects',
            'guides/worktrees',
            'guides/management',
          ],
        },
        { label: 'Reference', items: ['reference/cli', 'reference/development'] },
      ],
    }),
    checkSite(),
  ],
});
