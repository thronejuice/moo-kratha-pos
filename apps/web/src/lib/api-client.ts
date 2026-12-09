import createClient from "openapi-fetch";

import type { paths } from "./api/schema";
import { authFetch } from "./auth/session";

// Same-origin client: requests go to /api/v1 on the current host (see next.config.ts and nginx).
// authFetch adds the bearer token and refreshes it transparently.
export const api = createClient<paths>({ baseUrl: "/api/v1", fetch: authFetch });
