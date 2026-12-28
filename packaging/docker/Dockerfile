FROM eclipse-temurin:25-jre
ARG TARGETARCH

COPY --chmod=755 gopher-linux-${TARGETARCH} /usr/local/bin/gopher
RUN install -d -o 1000 -g 1000 /server

USER 1000:1000
WORKDIR /server
VOLUME /server
EXPOSE 25565
ENTRYPOINT ["gopher"]
