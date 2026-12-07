import js from '@eslint/js';
import reactHooks from 'eslint-plugin-react-hooks';
import globals from 'globals';
import tseslint from 'typescript-eslint';

export default tseslint.config(
  { ignores: ['dist'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: ['src/**/*.{ts,tsx}'],
    languageOptions: { globals: globals.browser },
    plugins: { 'react-hooks': reactHooks },
    rules: {
      ...reactHooks.configs.recommended.rules,
      // Barrel imports from '@babylonjs/core' defeat tree shaking (the prototype shipped 7 MB).
      'no-restricted-imports': [
        'error',
        {
          paths: [
            {
              name: '@babylonjs/core',
              message: "Use deep imports, e.g. '@babylonjs/core/Engines/engine'.",
            },
          ],
          patterns: [
            {
              // The same barrel under its other names, plus per-folder barrels.
              regex: '^@babylonjs/core/((.*/)?(index|pure)(\\.js)?|Legacy(/.*)?)$',
              message: "Barrel import. Use the module's own path, e.g. '@babylonjs/core/Engines/engine'.",
            },
            {
              group: ['**/prototypes/**'],
              message: 'prototypes/ is throwaway code and must not be imported (PLAN.md section 13).',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['vite.config.ts', 'eslint.config.js'],
    languageOptions: { globals: globals.node },
  },
  {
    // Puppeteer scripts mix Node code with callbacks that run inside the page.
    files: ['scripts/**/*.mjs'],
    languageOptions: { globals: { ...globals.node, ...globals.browser } },
  },
);
