import { defineConfig } from 'vite'

export default defineConfig({
  server: {
    host: '127.0.0.1',
    proxy: {
      '/api/': {
        target: 'http://127.0.0.1:' + (process.env.API_PORT || '8080'),
        rewrite: path => path.slice(4),
      },
    },
  },
})
