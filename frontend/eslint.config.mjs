import tseslint from 'typescript-eslint'

export default [
  ...tseslint.configs.recommended,
  { rules: { 'no-debugger': 'error', 'no-constant-condition': 'error', 'no-unreachable': 'error' } },
]
