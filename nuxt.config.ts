import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const rootDir = dirname(fileURLToPath(import.meta.url))
const pkg = JSON.parse(readFileSync(join(rootDir, 'package.json'), 'utf8')) as {
  version: string
}

// https://nuxt.com/docs/api/configuration/nuxt-config
export default defineNuxtConfig({
  modules: [
    '@nuxt/eslint',
    '@nuxt/ui',
    '@nuxtjs/i18n'
  ],

  ssr: false,

  // server/ contains Go sources only; Nitro is used solely for static generation.
  serverDir: join(rootDir, '.nuxt', 'empty-server'),

  devtools: {
    enabled: false
  },

  css: ['~/assets/css/main.css'],

  vue: {
    compilerOptions: {
      isCustomElement: tag => tag.startsWith('cap-')
    }
  },

  colorMode: {
    preference: 'system',
    fallback: 'light'
  },

  runtimeConfig: {
    appVersion: pkg.version,
    public: { appVersion: pkg.version }
  },

  devServer: {
    host: '127.0.0.1',
    port: 3000
  },

  compatibilityDate: '2026-06-30',

  nitro: {
    publicAssets: [
      {
        baseURL: '/cap',
        dir: join(rootDir, 'node_modules/@cap.js/wasm/browser'),
        maxAge: 60 * 60 * 24 * 30
      }
    ],
    devProxy: {
      '/api': { target: 'http://127.0.0.1:6892/api', changeOrigin: false },
      '/images': { target: 'http://127.0.0.1:6892/images', changeOrigin: false },
      '/thumb': { target: 'http://127.0.0.1:6892/thumb', changeOrigin: false }
    },
    prerender: { crawlLinks: false, routes: ['/'] }
  },

  vite: {
    server: {
      allowedHosts: ['localhost', '127.0.0.1']
    }
  },

  eslint: {
    config: {
      stylistic: {
        commaDangle: 'never',
        braceStyle: '1tbs'
      }
    }
  },

  i18n: {
    locales: [
      { code: 'zh-CN', name: '简体中文', language: 'zh-CN', file: 'zh-CN.json' },
      { code: 'en', name: 'English', language: 'en', file: 'en.json' }
    ],
    defaultLocale: 'zh-CN',
    langDir: 'locales',
    strategy: 'no_prefix',
    detectBrowserLanguage: {
      cookieKey: 'pic_locale',
      fallbackLocale: 'zh-CN'
    }
  }
})
