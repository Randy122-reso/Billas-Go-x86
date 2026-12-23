# ZeroTier container rakitan sendiri §17.8.3: binary resmi zerotier-one +
# iproute2 + iptables untuk entrypoint. Versi dipin via --build-arg.
# Bukan image komunitas: isi dan entrypoint bisa diaudit.
FROM --platform=linux/amd64 debian:bookworm-slim
ARG ZEROTIER_VERSION=1.14.2
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates curl gnupg iproute2 iptables \
 && curl -fsSL https://install.zerotier.com/ | bash \
 && apt-get purge -y curl gnupg \
 && rm -rf /var/lib/apt/lists/*
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
VOLUME ["/var/lib/zerotier-one"]
ENTRYPOINT ["/entrypoint.sh"]
