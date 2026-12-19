# Build static marketing site and the shared app frontend for /player
# glibc, not Alpine: rolldown 1.4.0's musl build crashes ("chunk.trackExternalMemory is not a function").
FROM node:26-bookworm-slim AS builder
ARG VERSION=0.0.0
WORKDIR /app/website
COPY website/package.json website/package-lock.json* ./
RUN npm ci
COPY website/ .
ENV VITE_APP_VERSION=${VERSION}
RUN npm run build

WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json* ./
RUN npm ci
COPY frontend/ .
RUN npm run build:web

FROM nginx:alpine
# Pick up security fixes published since the base image was built.
RUN apk upgrade --no-cache
COPY website/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=builder /app/website/dist /usr/share/nginx/html
COPY --from=builder /app/frontend/dist /usr/share/nginx/html/player
EXPOSE 80
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1/ || exit 1
