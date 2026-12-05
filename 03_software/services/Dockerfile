# SPDX-License-Identifier: Apache-2.0
FROM golang:1.24-bookworm AS build

WORKDIR /src
COPY services/go.mod services/go.sum ./
RUN go mod download
COPY services/ .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/hostd ./cmd/hostd

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/hostd /hostd
COPY dashboard /dashboard
ENV DASHBOARD_DIR=/dashboard
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/hostd"]
