import createClient from "openapi-fetch";

import type { paths } from "./api/schema";

// Guests have no account. They hold a customer token that /customer/resolve issued for their table's
// session; it lives only in memory, and the page scans again (resolves) after a reload.
let customerToken: string | null = null;

export function setCustomerToken(token: string | null) {
  customerToken = token;
}

function customerFetch(request: Request): Promise<Response> {
  if (!customerToken) return fetch(request);
  const headers = new Headers(request.headers);
  headers.set("Authorization", `Bearer ${customerToken}`);
  return fetch(new Request(request, { headers }));
}

export const customerApi = createClient<paths>({ baseUrl: "/api/v1", fetch: customerFetch });
