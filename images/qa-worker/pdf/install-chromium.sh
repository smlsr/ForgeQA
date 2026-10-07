#!/bin/sh
# Installs headless Chromium and the fonts the monthly report needs into a
# Debian or Ubuntu based image. Run it as a RUN step in a layer that needs
# PDFs, then COPY forge-qa-pdf next to it:
#
#   COPY images/qa-worker/pdf/install-chromium.sh images/qa-worker/pdf/forge-qa-pdf /tmp/pdf/
#   RUN /tmp/pdf/install-chromium.sh && install -m 0755 /tmp/pdf/forge-qa-pdf /usr/local/bin/forge-qa-pdf
set -eu

export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends chromium fonts-liberation fonts-dejavu-core ca-certificates
rm -rf /var/lib/apt/lists/*
chromium --version
