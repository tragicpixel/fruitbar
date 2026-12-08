# Fruitbar UI

React client for Fruitbar's users, products, and orders APIs. Uses Vite for development/builds and Vitest with Testing Library for regression tests.

See the [project README](../README.md) for database setup, demo credentials, API contracts, and the complete development workflow.

```sh
npm ci
npm start
npm test
npm run build
```

Use Node.js 24.15+ or 26+. Vite proxies `/api/orders`, `/api/users`, and `/api/products` to the local Go APIs on ports 8000, 8001, and 8002. The production nginx configuration provides the same URLs.
