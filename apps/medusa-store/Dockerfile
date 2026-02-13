# =============================================
# BACKEND BUILD STAGE
# =============================================
FROM node:20-alpine AS backend-builder
WORKDIR /app
COPY medusa-backend/package.json medusa-backend/package-lock.json ./
COPY medusa-backend/.npmrc ./
RUN npm ci --omit=dev --ignore-scripts && \
    cp -R node_modules /tmp/prod_node_modules && \
    npm ci
COPY medusa-backend/ ./
RUN npm run build
# Compile medusa-config.ts to JS so the production image can load it
# without needing typescript/ts-node/swc (which are devDependencies).
RUN npx tsc medusa-config.ts \
    --outDir . \
    --module Node16 \
    --moduleResolution Node16 \
    --esModuleInterop \
    --target ES2021 \
    --skipLibCheck \
    --declaration false

# =============================================
# BACKEND PRODUCTION STAGE
# =============================================
FROM node:20-alpine AS backend
WORKDIR /app
RUN addgroup -S medusa && adduser -S medusa -G medusa
COPY --from=backend-builder --chown=medusa:medusa /tmp/prod_node_modules ./node_modules
COPY --from=backend-builder --chown=medusa:medusa /app/.medusa ./.medusa
COPY --from=backend-builder --chown=medusa:medusa /app/package.json ./
COPY --from=backend-builder --chown=medusa:medusa /app/medusa-config.js ./
COPY --from=backend-builder --chown=medusa:medusa /app/tsconfig.json ./
# Copy static assets if they exist
COPY --from=backend-builder --chown=medusa:medusa /app/static ./static
# medusa build outputs the admin UI to .medusa/server/public/admin/
# but medusa start expects it at ./public/admin/ relative to the project root
COPY --from=backend-builder --chown=medusa:medusa /app/.medusa/server/public/admin ./public/admin
ENV NODE_ENV=production
ENV MEDUSA_ADMIN_ONBOARDING_TYPE=nextjs
# These must be provided at runtime
ENV DATABASE_URL=""
ENV REDIS_URL=""
ENV JWT_SECRET=""
ENV COOKIE_SECRET=""
ENV STORE_CORS=""
ENV ADMIN_CORS=""
ENV AUTH_CORS=""
EXPOSE 9000
USER medusa
CMD ["npx", "medusa", "start"]

# =============================================
# STOREFRONT STAGE (dev mode)
# =============================================
# Runs `next dev` so env vars are read fresh from process.env on every
# request — no build-time inlining, no placeholder tricks needed.
# Pass real values at `docker run` time via -e flags.
FROM node:20-alpine AS storefront
WORKDIR /app

COPY medusa-storefront/package.json medusa-storefront/package-lock.json ./
RUN npm ci
COPY medusa-storefront/ ./

ENV NEXT_TELEMETRY_DISABLED=1
ENV PORT=8000

# Provided at runtime via `docker run -e`
ENV MEDUSA_BACKEND_URL=""
ENV MEDUSA_PUBLISHABLE_KEY=""

EXPOSE 8000
CMD ["npx", "next", "dev", "-p", "8000", "-H", "0.0.0.0"]
