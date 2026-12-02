# Build and test tools for T3 Paper: Qt 6.8 (the tablet's version, OS 3.27), its rcc, and
# AppLoad's PC emulator (asivery/rm-appload, GPL-3.0, built here for testing only, never shipped).
FROM debian:trixie
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      build-essential git ca-certificates qmake6 qt6-base-dev qt6-base-dev-tools qt6-declarative-dev qml-qt6 \
      qml6-module-qtquick qml6-module-qtquick-controls qml6-module-qtquick-templates qml6-module-qtquick-layouts \
      qml6-module-qtquick-window qml6-module-qtqml-workerscript qml6-module-qt-labs-folderlistmodel \
      qml6-module-qtquick-shapes xvfb xdotool imagemagick x11-utils fonts-noto-core fonts-noto-mono \
    && rm -rf /var/lib/apt/lists/*
ARG APPLOAD_COMMIT=df974a6d641f37492df04013c53df2e5d6403488
RUN git clone https://github.com/asivery/rm-appload /opt/appload && cd /opt/appload && git checkout $APPLOAD_COMMIT \
    && sed -i 's#width: 1620 / 4#width: 1620 / 2#; s#height: 2160 / 4#height: 2160 / 2#' _start.qml \
    && qmake6 . && make -j"$(nproc)"
ENV PATH=/usr/lib/qt6/libexec:$PATH
