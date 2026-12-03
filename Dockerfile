FROM node:24-bookworm-slim AS runtime
ENV PLAYWRIGHT_BROWSERS_PATH=/opt/browsers \
    PLAYWRIGHT_CLI_PATH=/opt/playwright/node_modules/playwright/cli.js \
    PLAYWRIGHT_NODEJS_PATH=/usr/local/bin/node
RUN npm install --prefix /opt/playwright playwright@1.62.1 && \
    node "$PLAYWRIGHT_CLI_PATH" install --with-deps --only-shell chromium && \
    rm -rf /var/lib/apt/lists/*

FROM golang:1.26-bookworm AS compile
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY schemas ./schemas
COPY webassets.go ./
COPY site/assets/flow.css site/assets/flow.js site/assets/review-dom.js ./site/assets/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /vire ./cmd/vire

FROM runtime
COPY --from=compile /vire /usr/local/bin/vire
ENTRYPOINT ["/usr/local/bin/vire"]
