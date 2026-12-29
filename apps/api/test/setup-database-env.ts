// Configuration is validated while AppModule is being imported, so the test
// database has to be in place before any spec file loads.
if (process.env.TEST_DATABASE_URL) {
  process.env.DATABASE_URL = process.env.TEST_DATABASE_URL;
}

import './setup-env';
