import js from '@eslint/js'
import pluginVue from 'eslint-plugin-vue'
import globals from 'globals'
import tseslint from 'typescript-eslint'

export default tseslint.config(
  {
    ignores: ['dist/**', 'coverage/**', 'playwright-report/**', 'test-results/**'],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  ...pluginVue.configs['flat/essential'],
  {
    files: ['**/*.{ts,vue}'],
    languageOptions: {
      globals: {
        ...globals.browser,
        ...globals.node,
      },
      parserOptions: {
        parser: tseslint.parser,
        extraFileExtensions: ['.vue'],
      },
    },
    rules: {
      'vue/multi-word-component-names': 'off',
      'vue/require-default-prop': 'off',
      '@typescript-eslint/consistent-type-imports': [
        'error',
        { prefer: 'type-imports' },
      ],
    },
  },
  {
    files: ['src/shared/**/*.{ts,vue}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['@/app/**', '@/features/**', '@/layouts/**', '@/pages/**'],
              message: 'shared is the lowest frontend layer and cannot depend on upper layers.',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['src/features/**/*.{ts,vue}'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: [
                '@/layouts/**',
                '@/pages/**',
                '../layouts/**',
                '../pages/**',
                '../../layouts/**',
                '../../pages/**',
                '../../../layouts/**',
                '../../../pages/**',
              ],
              message: 'Feature code cannot depend on route compositions or layouts.',
            },
          ],
        },
      ],
    },
  },
  {
    files: ['src/pages/**/*.{ts,vue}', 'src/layouts/**/*.{ts,vue}'],
    ignores: ['src/pages/**/*.test.ts', 'src/layouts/**/*.test.ts'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            {
              group: ['@/shared/api/**', '../shared/api/**', '../../shared/api/**'],
              message: 'Pages and layouts consume feature APIs; endpoint ownership belongs in features.',
            },
          ],
        },
      ],
    },
  },
)
