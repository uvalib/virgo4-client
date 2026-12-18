 /*global process */

import { fileURLToPath, URL } from 'url'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// https://vitejs.dev/config/
export default defineConfig({
   define: {
      // enable hydration mismatch details in production build
      __VUE_PROD_HYDRATION_MISMATCH_DETAILS__: 'true'
   },
   plugins: [vue()],
   resolve: {
      alias: {
         '@': fileURLToPath(new URL('./src', import.meta.url))
      }
   },
   // Use Vite's default build file naming: assets/[name]-[hash].ext, where the hash is derived
   // from file content. Changed files get new names (cache busting); unchanged files keep their
   // names across releases, so tabs left open from an older release break less often.
   server: { // this is used in dev mode only
      proxy: {
         '/api': {
            target: process.env.V4_CONFIG, // export V4_CONFIG=http://localhost:8095
            changeOrigin: true,
            logLevel: 'debug'
          },
          '/authenticate/netbadge': {
            target: process.env.V4_CONFIG,
            changeOrigin: true,
            logLevel: 'debug'
          },
          '/authenticate/public': {
            target: process.env.V4_CONFIG,
            changeOrigin: true,
            logLevel: 'debug'
          },
          '/authorize': {
            target: process.env.V4_CONFIG,
            changeOrigin: true,
            logLevel: 'debug'
          },
          '/config': {
            target: process.env.V4_CONFIG,
            changeOrigin: true,
            logLevel: 'debug'
          },
          '/healthcheck': {
            target: process.env.V4_CONFIG,
            changeOrigin: true,
            logLevel: 'debug'
          },
          '/metrics': {
            target: process.env.V4_CONFIG,
            changeOrigin: true,
            logLevel: 'debug'
          },
          '/signout': {
            target: process.env.V4_CONFIG,
            changeOrigin: true,
            logLevel: 'debug'
          },
          '/version': {
            target: process.env.V4_CONFIG,
            changeOrigin: true,
            logLevel: 'debug'
          },
      }
   },
   css: {
      preprocessorOptions : {
          scss: {
              api: "modern-compiler",
              additionalData: `@use "@/assets/theme/colors.scss" as *;`
          },
      }
   },
})


