import path from "path"
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import { VitePWA } from 'vite-plugin-pwa'

// https://vitejs.dev/config/
export default defineConfig({
    plugins: [react(), VitePWA({
        registerType: 'autoUpdate',
        injectRegister: 'auto',
        includeAssets: [],
        manifest: {
            name: 'Singgah Coffee POS',
            short_name: 'Singgah POS',
            description: 'POS System for Singgah Coffee',
            theme_color: '#4B3621',
            background_color: '#F5F0E6',
            display: 'standalone',
            orientation: 'any',
            start_url: '/',
            scope: '/',
            icons: [
                {
                    src: '/pwa-192x192.png',
                    sizes: '192x192',
                    type: 'image/png',
                    purpose: 'any'
                },
                {
                    src: '/pwa-512x512.png',
                    sizes: '512x512',
                    type: 'image/png',
                    purpose: 'any'
                },
                {
                    src: '/pwa-512x512.png',
                    sizes: '512x512',
                    type: 'image/png',
                    purpose: 'maskable'
                }
            ]
        },
        workbox: {
            globPatterns: ['**/*.{js,css,html,svg,png,woff2}'],
            cleanupOutdatedCaches: true,
            runtimeCaching: [
                {
                    urlPattern: ({ url }) => url.pathname.startsWith('/api/'),
                    handler: 'NetworkFirst',
                    options: {
                        cacheName: 'api-cache',
                        expiration: { maxEntries: 50, maxAgeSeconds: 300 },
                    },
                },
            ],
        }
    })],
    resolve: {
        alias: {
            "@": path.resolve(__dirname, "./src"),
        },
    },
    build: {
        rollupOptions: {
            output: {
                // Pisahkan vendor besar agar chunk utama tidak melebihi batas
                // peringatan Vite dan browser dapat mem-cache vendor secara terpisah.
                manualChunks(id) {
                    if (!id.includes('node_modules')) return
                    if (id.includes('xlsx')) return 'vendor-xlsx'
                    if (id.includes('recharts') || id.includes('d3-')) return 'vendor-charts'
                    // Sisanya (React, Redux, router, dsb.) dalam satu vendor
                    // agar tidak terbentuk circular chunk antar-group.
                    return 'vendor'
                },
            },
        },
    },
    server: {
        host: '0.0.0.0',
        port: 3000,
        proxy: {
            '/api': {
                target: process.env.VITE_PROXY_TARGET || 'http://localhost:8080',
                changeOrigin: true,
            },
            '/uploads': {
                target: process.env.VITE_PROXY_TARGET || 'http://localhost:8080',
                changeOrigin: true,
            },
        },
        watch: {
            usePolling: true,
        },
    },
})
