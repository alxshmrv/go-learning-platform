FROM node:24-alpine@sha256:a0b9bf06e4e6193cf7a0f58816cc935ff8c2a908f81e6f1a95432d679c54fbfd AS build

WORKDIR /app
ARG VITE_OIDC_URL=http://keycloak.localhost:18081
ARG VITE_OIDC_REALM=platform
ARG VITE_OIDC_CLIENT_ID=platform-web
ENV VITE_OIDC_URL=${VITE_OIDC_URL} \
    VITE_OIDC_REALM=${VITE_OIDC_REALM} \
    VITE_OIDC_CLIENT_ID=${VITE_OIDC_CLIENT_ID}
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:1.29-alpine@sha256:5616878291a2eed594aee8db4dade5878cf7edcb475e59193904b198d9b830de
ARG VITE_OIDC_URL=http://keycloak.localhost:18081
COPY nginx.conf /etc/nginx/conf.d/default.conf
RUN sed -i "s|__OIDC_CONNECT_SRC__|${VITE_OIDC_URL}|g" /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
ENTRYPOINT ["nginx", "-g", "daemon off;"]
