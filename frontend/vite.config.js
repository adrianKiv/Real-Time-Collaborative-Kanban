import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: { port: 5173, strictPort: true },
  // vitest transforms JSX without the React plugin's automatic runtime unless
  // esbuild is told explicitly.
  esbuild: { jsx: 'automatic' },
  build: {
    rollupOptions: {
      output: {
        // Keep React in its own cacheable chunk so a board visit does not
        // re-download the framework. Everything else stays with its route
        // (the board pulls dnd-kit lazily). Rolldown (Vite 8) only accepts
        // the function form here.
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined
          if (/node_modules[\\/](react|react-dom|react-router|react-router-dom|scheduler)[\\/]/.test(id)) {
            return 'react'
          }
          return undefined
        },
      },
    },
  },
  test: {
    environment: 'jsdom',
    include: ['src/**/*.test.{js,jsx}'],
  },
})
