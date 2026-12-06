# Jenkins with Go, Node.js, pnpm, golangci-lint and sonar-scanner built in
# (no Docker-in-Docker, to save RAM on an 8 GB machine).
FROM jenkins/jenkins:lts-jdk21

ARG GO_VERSION=1.27.4
ARG NODE_VERSION=26.14.0
ARG PNPM_VERSION=12.26.0
ARG GOLANGCI_VERSION=2.15.0
ARG SONAR_SCANNER_VERSION=8.5.0.16571

USER root
RUN apt-get update \
    && apt-get install -y --no-install-recommends curl unzip xz-utils ca-certificates \
    && rm -rf /var/lib/apt/lists/*

RUN curl -fsSL https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz | tar -C /usr/local -xz
RUN curl -fsSL https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-x64.tar.xz \
      | tar -C /usr/local --strip-components=1 -xJ \
    && npm install -g pnpm@${PNPM_VERSION}
RUN curl -fsSL https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_VERSION}/golangci-lint-${GOLANGCI_VERSION}-linux-amd64.tar.gz \
      | tar -xz -C /tmp \
    && mv /tmp/golangci-lint-${GOLANGCI_VERSION}-linux-amd64/golangci-lint /usr/local/bin/
RUN curl -fsSL -o /tmp/scanner.zip https://binaries.sonarsource.com/Distribution/sonar-scanner-cli/sonar-scanner-cli-${SONAR_SCANNER_VERSION}-linux-x64.zip \
    && unzip -q /tmp/scanner.zip -d /opt \
    && ln -s /opt/sonar-scanner-${SONAR_SCANNER_VERSION}-linux-x64/bin/sonar-scanner /usr/local/bin/sonar-scanner \
    && rm /tmp/scanner.zip

ENV PATH="/usr/local/go/bin:/var/jenkins_home/go/bin:${PATH}" \
    GOPATH=/var/jenkins_home/go \
    GOFLAGS=-p=2
USER jenkins

RUN jenkins-plugin-cli --plugins \
      git github-branch-source workflow-aggregator workflow-multibranch \
      credentials-binding timestamper ws-cleanup
