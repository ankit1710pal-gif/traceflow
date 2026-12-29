FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go .
COPY cmd ./cmd
RUN CGO_ENABLED=0 go build -o /collector . && CGO_ENABLED=0 go build -o /demo ./cmd/demo

FROM scratch AS collector
COPY --from=build /collector /demo /
USER 65532
ENTRYPOINT ["/collector"]

FROM node:24-bookworm-slim AS dashboard
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
COPY package*.json ./
RUN npm ci
COPY app ./app
COPY *.mjs tsconfig.json ./
RUN npm run build && chown -R node:node .next
USER node
CMD ["npm","start"]
