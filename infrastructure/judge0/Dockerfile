FROM judge0/judge0:1.13.1@sha256:6b5d6a66aa19a8e878a52ea3c6a560afc1086734d96e2885b561fd5c6018f082

USER root

ARG ISOLATE_COMMIT=9c84554464d2aa9161a424e70af67f4210a12c45
ARG ISOLATE_SHA256=d551ac7cf1b1f4fd3909153f35dd30ad56719f3d221121c6d2217f0405ed532e
ARG GO_VERSION=1.26.5
ARG GO_SHA256=5c2c3b16caefa1d968a94c1daca04a7ca301a496d9b086e17ad77bb81393f053

LABEL org.opencontainers.image.source="https://github.com/judge0/judge0"
LABEL platform.isolate.source="https://github.com/ioi/isolate/commit/9c84554464d2aa9161a424e70af67f4210a12c45"
LABEL platform.go.version="${GO_VERSION}"
LABEL platform.go.source="https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz"

RUN sed -i 's|http://deb.debian.org/debian|http://archive.debian.org/debian|g' /etc/apt/sources.list && \
    sed -i 's|http://security.debian.org/debian-security|http://archive.debian.org/debian-security|g' /etc/apt/sources.list && \
    printf 'Acquire::Check-Valid-Until "false";\n' > /etc/apt/apt.conf.d/99no-check-valid-until && \
    apt-get update && \
    apt-get install -y --no-install-recommends \
      build-essential \
      ca-certificates \
      curl \
      libcap-dev \
      libsystemd-dev \
      patch \
      pkg-config && \
    rm -rf /var/lib/apt/lists/*

# Judge0 CE 1.13.1 ships Go 1.13.5. Replace it with the same pinned patch
# toolchain as the platform, disable toolchain/module downloads, and update the
# language seed that is reapplied on every Judge0 server start.
COPY go-compile /usr/local/bin/platform-go-compile

RUN chmod 0755 /usr/local/bin/platform-go-compile && \
    curl --fail --show-error --location \
      "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" \
      --output /tmp/go.tar.gz && \
    echo "${GO_SHA256}  /tmp/go.tar.gz" | sha256sum --check --strict && \
    mkdir -p "/usr/local/go-${GO_VERSION}" && \
    tar --extract --gzip --strip-components=1 --file=/tmp/go.tar.gz --directory="/usr/local/go-${GO_VERSION}" && \
    ln -s "/usr/local/go-${GO_VERSION}" /usr/local/go-platform && \
    test "$(/usr/local/go-${GO_VERSION}/bin/go version)" = "go version go${GO_VERSION} linux/amd64" && \
    mkdir -p /usr/local/go-build-cache && \
    HOME=/tmp GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=0 GOCACHE=/usr/local/go-build-cache \
      /usr/local/go-${GO_VERSION}/bin/go install -trimpath std && \
    test "$(find /usr/local/go-build-cache -type f | wc -l)" -gt 100 && \
    sed -i \
      -e "s|name: \"Go (1.13.5)\"|name: \"Go (${GO_VERSION})\"|" \
      -e "s|GOCACHE=/tmp/.cache/go-build /usr/local/go-1.13.5/bin/go build %s main.go|/usr/local/bin/platform-go-compile %s|" \
      /api/db/languages/active.rb && \
    grep -Fq "name: \"Go (${GO_VERSION})\"" /api/db/languages/active.rb && \
    grep -Fq "/usr/local/bin/platform-go-compile" /api/db/languages/active.rb && \
    ! grep -q "go-1.13.5" /api/db/languages/active.rb && \
    rm -rf /usr/local/go-1.13.5 /tmp/go.tar.gz

COPY isolate-cgroup-v2.patch /tmp/isolate-cgroup-v2.patch
COPY isolate-compiler-limits.patch /tmp/isolate-compiler-limits.patch

RUN curl --fail --show-error --location \
      "https://github.com/ioi/isolate/archive/${ISOLATE_COMMIT}.tar.gz" \
      --output /tmp/isolate.tar.gz && \
    echo "${ISOLATE_SHA256}  /tmp/isolate.tar.gz" | sha256sum --check --strict && \
    mkdir /tmp/isolate && \
    tar --extract --gzip --strip-components=1 --file=/tmp/isolate.tar.gz --directory=/tmp/isolate && \
    cd /tmp/isolate && \
    patch -p1 < /tmp/isolate-cgroup-v2.patch && \
    make install PREFIX=/usr/local && \
    cd /api && \
    test "$(grep -c 'cg-timing' /api/app/jobs/isolate_job.rb)" = "3" && \
    sed -i '/submission.enable_per_process_and_thread_time_limit.*cg-timing/d' /api/app/jobs/isolate_job.rb && \
    ! grep -q 'cg-timing' /api/app/jobs/isolate_job.rb && \
    patch -p1 < /tmp/isolate-compiler-limits.patch && \
    grep -Fq 'COMPILER_MEMORY_LIMIT = Integer(ENV.fetch("PLATFORM_COMPILER_MEMORY_LIMIT", "1048576"))' /api/app/jobs/isolate_job.rb && \
    grep -Fq '#{COMPILER_MEMORY_LIMIT}' /api/app/jobs/isolate_job.rb && \
    rm -rf /tmp/isolate /tmp/isolate.tar.gz /tmp/isolate-cgroup-v2.patch /tmp/isolate-compiler-limits.patch

# Judge0 1.13.1 only reports queues that have already received a job. Include
# queues advertised by registered workers so readiness is truthful on a clean
# database before the first submission.
COPY health_controller.rb /api/app/controllers/health_controller.rb
RUN chown judge0:judge0 /api/app/controllers/health_controller.rb

USER judge0
