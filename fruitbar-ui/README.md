# Fruitbar UI

React client for Fruitbar's users, products, and orders APIs. Uses Vite for development/builds and Vitest with Testing Library for regression tests.

See the [project README](../README.md) for the demo and credentials, and the [development guide](../docs/development.md) for database setup, tests, and recording instructions.

The development guide starts both the APIs and Vite. To run frontend checks separately, use the following from `fruitbar-ui`:

```sh
npm ci
npm test
npm run build
```

Use Node.js 24.15+ within the 24.x release line, or Node.js 26+. Vite proxies `/api/orders`, `/api/users`, and `/api/products` to the local Go APIs on ports 8000, 8001, and 8002. The production nginx configuration provides the same URLs.

`npm start` starts only Vite. Use it when the APIs are started independently and port 3000 is free.
