# './manage.sh secaudit' reads the version of Go from this line, so it checks what a release is built with.
# stay on bookworm: a binary built against a newer glibc does not start on older distributions.
FROM golang:1.26.12-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0

RUN dpkg --add-architecture arm64
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential \
    ca-certificates \
    file \
    gcc-aarch64-linux-gnu \
    gcc-mingw-w64 \
    git \
    libc6-dev-arm64-cross \
    tcl \
    tcl-dev \
    tk \
    tk-dev \
    wget \
    libxcomposite-dev \
    libxdamage-dev \
    libxext-dev \
    libxfixes-dev \
    tcl-dev:arm64 \
    tk-dev:arm64 \
    libx11-dev:arm64 \
    libxcomposite-dev:arm64 \
    libxdamage-dev:arm64 \
    libxext-dev:arm64 \
    libxfixes-dev:arm64 \
    zlib1g-dev:arm64 \
    libc6-dev:arm64

# every download is a fixed version and is checked against its sha256 before it is used.
# to change a version, change its sha256 too: GitHub shows it beside each release's files.
RUN wget --quiet https://github.com/linuxdeploy/linuxdeploy/releases/download/1-alpha-20251107-1/linuxdeploy-x86_64.AppImage -O /usr/local/bin/linuxdeploy \
    && echo "c20cd71e3a4e3b80c3483cef793cda3f4e990aca14014d23c544ca3ce1270b4d  /usr/local/bin/linuxdeploy" | sha256sum --check \
    && chmod +x /usr/local/bin/linuxdeploy

RUN wget --quiet https://github.com/upx/upx/releases/download/v5.0.2/upx-5.0.2-amd64_linux.tar.xz \
    && echo "ddc2654063fe4dc80d95b420788494e4db078ebb01a650692d623b5a9906e61e  upx-5.0.2-amd64_linux.tar.xz" | sha256sum --check \
    && tar -xf upx-5.0.2-amd64_linux.tar.xz \
    && mv upx-5.0.2-amd64_linux/upx /usr/local/bin/upx \
    && rm -r upx-5.0.2-amd64_linux.tar.xz upx-5.0.2-amd64_linux

RUN wget --quiet https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-x86_64.AppImage -O /usr/local/bin/appimagetool \
    && echo "ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0  /usr/local/bin/appimagetool" | sha256sum --check \
    && chmod +x /usr/local/bin/appimagetool

# linuxdeploy and appimagetool are AppImages. this has them unpack themselves to run, where mounting
# themselves needs a privileged container.
ENV APPIMAGE_EXTRACT_AND_RUN=1

# the program at the start of an AppImage that mounts and runs it.
# without this file, linuxdeploy and appimagetool each download the latest one, unchecked, during a release.
# LDAI_RUNTIME_FILE is read by linuxdeploy, and by release.sh for appimagetool.
ENV LDAI_RUNTIME_FILE=/usr/local/share/appimage-runtime-x86_64
RUN wget --quiet https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-x86_64 -O "$LDAI_RUNTIME_FILE" \
    && echo "2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d  $LDAI_RUNTIME_FILE" | sha256sum --check

ARG BUILD_UID=2000
ARG BUILD_GID=2000
RUN groupadd -g "$BUILD_GID" builder \
    && useradd -m -u "$BUILD_UID" -g "$BUILD_GID" -s /bin/bash builder

WORKDIR /app

ENV IS_DOCKER 1

VOLUME ["/release"]

USER builder
CMD ["./release.sh"]
