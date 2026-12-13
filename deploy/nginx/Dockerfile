FROM node:26-alpine AS build
WORKDIR /app
COPY package.json package-lock.json tsconfig.base.json ./
COPY packages/shared packages/shared
COPY apps/web apps/web
COPY apps/api/package.json apps/api/
# O npm ci confere o lock com todos os workspaces, mesmo os que não vão na imagem.
COPY apps/celular/package.json apps/celular/
RUN npm ci -w @conceito/shared -w @conceito/web --include-workspace-root
# Públicos por natureza (ADR 0003): vão dentro do JavaScript. Trocar exige refazer a imagem.
ARG VITE_FIREBASE_API_KEY VITE_FIREBASE_AUTH_DOMAIN VITE_FIREBASE_PROJECT_ID VITE_FIREBASE_APP_ID
RUN npm run build -w @conceito/shared && npm run build -w @conceito/web

FROM nginx:stable-alpine
ENV NGINX_ENVSUBST_FILTER=^FIREBASE_ FIREBASE_AUTH_DOMAIN=sem-firebase.invalid
# Conexões paradas na porta pública não podem esgotar as da rede privada.
RUN sed -i 's/worker_connections .*/worker_connections 16384;/' /etc/nginx/nginx.conf
COPY deploy/nginx/*.template /etc/nginx/templates/
COPY --from=build /app/apps/web/dist /usr/share/nginx/html
EXPOSE 80 8443
