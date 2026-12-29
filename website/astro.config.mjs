import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import starlightLinksValidator from 'starlight-links-validator';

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
        '@fontsource/poppins/500.css',
        '@fontsource/poppins/600.css',
        '@fontsource-variable/manrope',
        './src/styles/agilelab.css',
      ],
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
  ],
});
