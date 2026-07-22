/** @type {import('next').NextConfig} */
const nextConfig = {
  // 'standalone' produces a self-contained server bundle — the same setting the
  // real FindITQ frontend uses so the Docker image stays small.
  output: "standalone",
  env: {
    NEXT_PUBLIC_APP_VERSION: "1.0.0",
  },
};

module.exports = nextConfig;
