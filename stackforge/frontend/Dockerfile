# syntax=docker/dockerfile:1
FROM node:24-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci

FROM node:24-alpine AS builder
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .
# NEXT_PUBLIC_* Next.js встраивает в клиентский бандл на этапе сборки, а не
# читает в рантейме контейнера — обычной environment: в compose для них
# недостаточно, нужен build-arg именно здесь.
ARG NEXT_PUBLIC_TERMINAL_PROXY_URL
ENV NEXT_PUBLIC_TERMINAL_PROXY_URL=$NEXT_PUBLIC_TERMINAL_PROXY_URL
RUN npm run build

FROM node:24-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production
RUN addgroup -S nodejs && adduser -S nextjs -G nodejs

COPY --from=builder /app/public ./public
COPY --from=builder --chown=nextjs:nodejs /app/.next/standalone ./
COPY --from=builder --chown=nextjs:nodejs /app/.next/static ./.next/static

USER nextjs
EXPOSE 3000
ENV PORT=3000
CMD ["node", "server.js"]
