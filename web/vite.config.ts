import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    // Prettier's lazy-loaded TypeScript parser plugin is a single ~890 kB chunk.
    chunkSizeWarningLimit: 950,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return undefined;
          // Keep Prettier's lazy dynamic imports split on demand.
          if (id.includes('/prettier/')) return undefined;
          if (id.includes('/@codemirror/lang-')) {
            return 'codemirror-lang';
          }
          if (id.includes('/@codemirror/') || id.includes('/@lezer/') || id.includes('/@uiw/react-codemirror/') || id.includes('/codemirror/')) {
            return 'codemirror';
          }
          if (id.includes('/lucide-react/')) {
            return 'lucide';
          }
          if (id.includes('/react/') || id.includes('/react-dom/') || id.includes('/scheduler/')) {
            return 'react';
          }
          return undefined;
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://app.localhost:8080',
      '/auth': 'http://app.localhost:8080',
      '/oauth': 'http://app.localhost:8080',
      '/.well-known': 'http://app.localhost:8080',
    },
  },
});
