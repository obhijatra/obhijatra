# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

# The server program and nothing else: no shell and no other programs that would need updates of their own.
# tools/ci/image.sh prepares the folder that this is built from.
FROM scratch
ARG TARGETARCH
COPY --chown=10001:10001 rootfs/ /
COPY obhijatra-${TARGETARCH} /obhijatra
USER 10001:10001
ENV OBHIJATRA_CONTAINER=1 OBHIJATRA_DATA=/data/data OBHIJATRA_KEYS=/data/keys/keys.json OBHIJATRA_BACKUPS=/backups
VOLUME ["/data", "/backups"]
EXPOSE 80 443
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=1m --timeout=20s --start-period=10m CMD ["/obhijatra", "status", "--answering"]
ENTRYPOINT ["/obhijatra"]
CMD ["serve"]
