FROM nginxinc/nginx-unprivileged:1.27-alpine
COPY deploy/nginx/default.conf.template /etc/nginx/templates/default.conf.template
COPY --chmod=755 deploy/nginx/16-gateway.envsh /docker-entrypoint.d/16-gateway.envsh
EXPOSE 8080
