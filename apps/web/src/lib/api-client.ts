import createClient from "openapi-fetch";

import type { paths } from "./api/schema";

// Same-origin client: requests go to /api/v1 on the current host (see next.config.ts and nginx).
export const api = createClient<paths>({ baseUrl: "/api/v1" });
