# The hosted PHP demos: plain PHP calling bindings on dply base through the bridge Worker (../hosted-bridge).
# Runs the same scripts as ../php, from the public workerkit repo (the SDK lives outside this folder).
# Env: BRIDGE_URL (https://demo-php-bridge.workers.base.dply.io) and BRIDGE_TOKEN (the bridge's secret).
FROM php:8.4-cli-alpine
ADD https://github.com/dply-io/workerkit/archive/refs/heads/main.tar.gz /tmp/workerkit.tgz
RUN mkdir -p /app/workerkit && tar xzf /tmp/workerkit.tgz --strip-components=1 -C /app/workerkit && rm /tmp/workerkit.tgz
COPY index.php /app/index.php
EXPOSE 8080
CMD ["php", "-S", "0.0.0.0:8080", "-t", "/app", "/app/index.php"]
