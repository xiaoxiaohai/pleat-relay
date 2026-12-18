FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go routes.go selfhosted.go admission.go coturn.go join_page.go join_page.html ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /routed .

FROM alpine:3.22
RUN addgroup -g 1001 routed && adduser -D -H -u 1001 -G routed routed \
    && mkdir -p /var/lib/pleat-routed && chown routed:routed /var/lib/pleat-routed \
    && chmod 0700 /var/lib/pleat-routed && ln -s routed /usr/local/bin/routed-admin
COPY --from=build /routed /usr/local/bin/routed
COPY LICENSE /usr/share/licenses/routed/LICENSE
COPY --from=build /usr/local/go/LICENSE /usr/share/licenses/routed/Go
COPY --from=build /go/pkg/mod/github.com/gorilla/websocket@*/LICENSE /usr/share/licenses/routed/gorilla-websocket
USER 1001:1001
ENTRYPOINT ["/usr/local/bin/routed"]
