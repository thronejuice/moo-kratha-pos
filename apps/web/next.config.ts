import type { NextConfig } from "next";

// In development the browser calls /api/* on the web origin and Next.js proxies it to Go.
// In Docker, nginx routes /api/* to the API before requests reach Next.js.
const apiOrigin = process.env.API_INTERNAL_URL ?? "http://localhost:8081";

const nextConfig: NextConfig = {
  output: "standalone",
  cacheComponents: true,
  partialPrefetching: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiOrigin}/api/:path*` }];
  },
};

export default nextConfig;
