FROM node:26-alpine AS build
WORKDIR /app
COPY package.json package-lock.json tsconfig.base.json ./
COPY packages/shared packages/shared
COPY apps/api apps/api
COPY apps/web/package.json apps/web/
# O npm ci confere o lock com todos os workspaces, mesmo os que não vão na imagem.
COPY apps/celular/package.json apps/celular/
RUN npm ci -w @conceito/shared -w @conceito/api --include-workspace-root
RUN npm run build -w @conceito/shared && npm run build -w @conceito/api
RUN npm prune --omit=dev -w @conceito/shared -w @conceito/api

FROM node:26-alpine
ENV NODE_ENV=production
WORKDIR /app
COPY --from=build /app/package.json ./
COPY --from=build /app/node_modules node_modules
COPY --from=build /app/packages/shared packages/shared
COPY --from=build /app/apps/api/package.json apps/api/
COPY --from=build /app/apps/api/dist apps/api/dist
USER node
EXPOSE 3000
CMD ["node", "--enable-source-maps", "apps/api/dist/main.js"]
