# syntax=docker/dockerfile:1
# Un solo contenedor (SPEC §13.11): binario estático con SQLite y la UI embebidos.

# Etapa 1: frontend. Node 26 no trae corepack: pnpm es el binario standalone del
# release, con versión fijada y hash verificado (SPEC §15). Nunca npm.
FROM --platform=$BUILDPLATFORM node:26-bookworm-slim@sha256:28147155d47dc31abe0a46e0d12b59b2fb3d0a2dcc5dc65fce76a074180b16fe AS ui
ARG PNPM_VERSION=12.16.1
ADD --checksum=sha256:565ff81174a14f6f7bd5d84c1b17e51031a80230d370a1fe24be5d16bd02a825 \
    https://github.com/pnpm/pnpm/releases/download/v${PNPM_VERSION}/pnpm-linux-x64.tar.gz /tmp/pnpm.tar.gz
RUN mkdir /opt/pnpm && tar -xzf /tmp/pnpm.tar.gz -C /opt/pnpm && rm /tmp/pnpm.tar.gz
ENV PATH=/opt/pnpm:$PATH
WORKDIR /src/ui
COPY ui/package.json ui/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY ui/ ./
RUN pnpm build

# Etapa 2: binario estático, sin CGO.
FROM --platform=$BUILDPLATFORM golang:1.27-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build
ARG TARGETOS TARGETARCH
# La pone release.yml desde la etiqueta (§13.9); un build local queda como "dev".
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=ui /src/ui/dist ./ui/dist
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/kudawiki ./cmd/kudawiki \
 && mkdir /out/data /out/keys

# Etapa final: sin shell ni gestor de paquetes, usuario sin privilegios.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
ARG VERSION=dev
ARG REVISION=
# source enlaza el paquete de ghcr.io con el repositorio: aparece en su página y hereda sus permisos.
LABEL org.opencontainers.image.title="Kudawiki" \
      org.opencontainers.image.description="La wiki del trabajo: wiki corporativa con aislamiento entre áreas" \
      org.opencontainers.image.source="https://github.com/athomo001/kudawiki" \
      org.opencontainers.image.licenses="AGPL-3.0-only" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"
COPY --from=build /out/kudawiki /kudawiki
# La licencia y los avisos de terceros viajan con el programa (ADR-0015). El corchete deja armar
# la imagen sin `make notices` (el CI); release.yml lo corre antes y falla si no puede.
COPY --from=build /src/LICENSE /src/THIRD_PARTY_NOTICE[S].txt /licenses/
# Los volúmenes nuevos heredan este dueño: así el usuario sin privilegios puede escribir.
COPY --from=build --chown=nonroot:nonroot /out/data /data
COPY --from=build --chown=nonroot:nonroot /out/keys /keys
ENV KUDAWIKI_DATA_DIR=/data \
    KUDAWIKI_MASTER_KEY_FILE=/keys/master.key
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s CMD ["/kudawiki", "healthcheck"]
ENTRYPOINT ["/kudawiki"]
CMD ["serve"]
