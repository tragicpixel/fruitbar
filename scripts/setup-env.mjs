import { randomBytes } from 'node:crypto';
import { writeFileSync } from 'node:fs';
const destination = new URL('../.env', import.meta.url);
const contents = `FRUITBAR_DB_HOSTNAME=127.0.0.1
FRUITBAR_DB_PORT=5433
FRUITBAR_DB_DATABASE=fruitbar
FRUITBAR_DB_USER=fruitbar
FRUITBAR_DB_PASSWORD=${randomBytes(24).toString('hex')}
FRUITBAR_DB_SSLMODE=disable
FRUITBAR_JWT_SECRET=${randomBytes(32).toString('hex')}
FRUITBAR_JWT_EXPIRATION_HOURS=24
`;
try {
  writeFileSync(destination, contents, { flag: 'wx', mode: 0o600 });
  console.log('Created .env with local database credentials and a random JWT secret.');
} catch (error) {
  if (error.code !== 'EEXIST') throw error;
  console.log('.env already exists; kept its current values.');
}
