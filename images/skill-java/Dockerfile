# Skill image: Java. Build context is images/skill-java. Tool versions live in versions.yaml (a test keeps the ARGs in step).
# Gradle and Maven are copied from their official images, which are pinned by digest.
ARG TEMURIN_VERSION=21.0.5
ARG GRADLE_VERSION=8.10.2
ARG MAVEN_VERSION=3.9.9

FROM gradle:${GRADLE_VERSION}-jdk21@sha256:963d59f7f22767da4efbcf46b661361b61af5fb88b0309da1071c4234c647eba AS gradle

FROM maven:${MAVEN_VERSION}-eclipse-temurin-21@sha256:3a4ab3276a087bf276f79cae96b1af04f53731bec53fb2e651aca79e4b10211e AS maven

FROM eclipse-temurin:${TEMURIN_VERSION}_11-jdk-jammy@sha256:021c3f5ab987cc52ec7f76e332e2e0c621bc4bf9376eaeff486c12ee9fb83acc
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa skill-java" \
      org.opencontainers.image.description="FORGE-QA sandbox for Java skills: Temurin JDK, Gradle, Maven" \
      org.opencontainers.image.source="https://bitbucket.org/ttec-digital-ip/hos-forgeqa" \
      org.opencontainers.image.vendor="FORGE-QA" \
      org.opencontainers.image.licenses="UNLICENSED" \
      org.opencontainers.image.version="${IMAGE_VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}"
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get install -y --no-install-recommends git ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=gradle /opt/gradle /opt/gradle
COPY --from=maven /usr/share/maven /opt/maven
RUN groupadd --gid 10001 skill \
 && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /bin/sh skill \
 && mkdir -p /workspace && chown 10001:10001 /workspace && chmod 1777 /tmp
ENV HOME=/tmp GRADLE_USER_HOME=/tmp/.gradle MAVEN_CONFIG=/tmp/.m2 \
    PATH=/opt/gradle/bin:/opt/maven/bin:$PATH
USER 10001:10001
WORKDIR /workspace
