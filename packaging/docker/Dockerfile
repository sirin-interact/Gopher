FROM --platform=$BUILDPLATFORM eclipse-temurin:25-jre AS folder
RUN install -d /new/server

FROM eclipse-temurin:25-jre
ARG TARGETARCH
LABEL org.opencontainers.image.source=https://github.com/sirin-interact/Gopher
LABEL org.opencontainers.image.licenses=MIT
LABEL org.opencontainers.image.title=Gopher
LABEL org.opencontainers.image.description="Minecraft: Java Edition server written in Go that runs Bukkit, Spigot and Paper plugins"

COPY --from=folder --chown=1000:1000 /new/ /
COPY --chmod=755 gopher-linux-${TARGETARCH} /usr/local/bin/gopher

USER 1000:1000
WORKDIR /server
VOLUME /server
EXPOSE 25565/tcp 25565/udp
ENTRYPOINT ["gopher"]
