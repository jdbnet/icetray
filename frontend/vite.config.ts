import { fileURLToPath } from 'node:url'
import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'
import wails from '@wailsio/runtime/plugins/vite'

const webPlayer = process.env.ICETRAY_WEB === '1'
const webApp = fileURLToPath(new URL('./src/web/app.ts', import.meta.url))
const webRuntime = fileURLToPath(new URL('./src/web/runtime.ts', import.meta.url))

function browserBindings(): Plugin {
  return {
    name: 'icetray-browser-bindings',
    enforce: 'pre',
    resolveId(source) {
      const id = source.replace(/\\/g, '/')
      if (id === '@wailsio/runtime') return webRuntime
      if (/bindings\/github\.com\/jdbnet\/icetray\/app(\.ts)?$/.test(id)) return webApp
      return null
    },
  }
}

export default defineConfig({
  base: webPlayer ? '/player/' : '/',
  resolve: webPlayer
    ? {
        alias: [
          { find: '@wailsio/runtime', replacement: webRuntime },
          {
            find: /^.*bindings\/github\.com\/jdbnet\/icetray\/app(\.ts)?$/,
            replacement: webApp,
          },
        ],
      }
    : undefined,
  server: {
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [vue(), tailwindcss(), webPlayer ? browserBindings() : wails('./bindings')],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
