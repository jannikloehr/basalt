# syntax=docker/dockerfile:1
FROM node:24-alpine@sha256:0b019592717d952c939500c73f855a8441f7b6d0b9ad4b4cdcaf086c7de477c4 AS build
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# User handbook (docs/handbuch) is built into the app as page "Hilfe";
# passed as extra build context. Manual build from the repository root:
#   docker build --build-context docs=docs -t grc-web web
COPY --from=docs handbuch /docs/handbuch
ENV HANDBUCH_DIR=/docs/handbuch
RUN npm run build

FROM nginxinc/nginx-unprivileged:1.29-alpine@sha256:0c79d56aee561a1d81c63f00eee5fb5fe29279560cdc55e91425133104c7fbe6
# Pull in security fixes of the Alpine base that are newer than the image.
USER root
RUN apk upgrade --no-cache && rm -rf /var/cache/apk/*
USER 101
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --chmod=0755 10-grc-origin.envsh /docker-entrypoint.d/10-grc-origin.envsh
COPY --chmod=0755 docker-entrypoint.sh /docker-entrypoint.d/40-grc-config.sh
COPY --from=build /src/dist /usr/share/nginx/html
EXPOSE 8080
