import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  server: {
    strictPort: true,
    proxy: Object.fromEntries([
      ['orders', 8000], ['users', 8001], ['products', 8002],
    ].map(([resource, port]) => [`/api/${resource}`, {
      target: `http://127.0.0.1:${port}`,
      rewrite: path => path.replace(/^\/api/, ''),
    }])),
  },
  test: {
    include: ['src/**/*.{test,spec}.{js,jsx}', 'demo/*.test.js'],
    environment: 'jsdom',
    globals: true,
    setupFiles: './src/setupTests.js',
    restoreMocks: true,
  },
});
