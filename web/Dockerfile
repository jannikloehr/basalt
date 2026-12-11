# syntax=docker/dockerfile:1
FROM node:24-alpine AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginxinc/nginx-unprivileged:1.29-alpine
# Pull in security fixes of the Alpine base that are newer than the image.
USER root
RUN apk upgrade --no-cache && rm -rf /var/cache/apk/*
USER 101
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --chmod=0755 10-grc-origin.envsh /docker-entrypoint.d/10-grc-origin.envsh
COPY --chmod=0755 docker-entrypoint.sh /docker-entrypoint.d/40-grc-config.sh
COPY --from=build /src/dist /usr/share/nginx/html
EXPOSE 8080
