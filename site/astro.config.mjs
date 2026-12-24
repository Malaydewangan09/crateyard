import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

export default defineConfig({
  site: 'https://malaydewangan09.github.io',
  base: '/crateyard',
  integrations: [
    starlight({
      title: 'Crateyard',
      description: 'Docker on your Mac in a small Linux VM that hands memory back when it goes quiet.',
      logo: { src: './src/assets/mark.svg' },
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/Malaydewangan09/crateyard' }],
      components: {
        ThemeProvider: './src/components/starlight/DarkTheme.astro',
        ThemeSelect: './src/components/starlight/NoThemeSelect.astro',
      },
      customCss: ['./src/styles/fonts.css', './src/styles/starlight.css'],
      sidebar: [
        { label: 'Start', items: ['docs', 'docs/build-from-source', 'docs/uninstall'] },
        { label: 'Snapshots', items: ['docs/snapshots', 'docs/branches'] },
        { label: 'More', items: [{ label: 'Features', link: '/features/' }, { label: 'Limits', link: '/limits/' }, { label: 'Privacy', link: '/privacy/' }] },
      ],
    }),
  ],
});
