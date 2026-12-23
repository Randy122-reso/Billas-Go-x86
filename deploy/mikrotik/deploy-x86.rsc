# Contoh deploy MikroTik RouterOS 7 x86_64 §17.6.5 dan §17.8.2 — TANPA SECRET.
# Sesuaikan nama interface, subnet, dan password di terminal admin.
# Jangan copy membabi buta; cek gerbang §17.6.1 lebih dulu.

# ==== 1. Bridge dan veth container subnet 172.29.18.0/24 ====
/interface/bridge/add name=bridge-billas comment="Billas container"
/ip/address/add address=172.29.18.1/24 interface=bridge-billas comment="Billas gateway"

/interface/veth/add name=veth-billas address=172.29.18.2/24 gateway=172.29.18.1
/interface/veth/add name=veth-cloudflared address=172.29.18.3/24 gateway=172.29.18.1
/interface/veth/add name=veth-tailscale address=172.29.18.4/24 gateway=172.29.18.1
/interface/veth/add name=veth-zerotier address=172.29.18.5/24 gateway=172.29.18.1

/interface/bridge/port/add bridge=bridge-billas interface=veth-billas
/interface/bridge/port/add bridge=bridge-billas interface=veth-cloudflared
/interface/bridge/port/add bridge=bridge-billas interface=veth-tailscale
/interface/bridge/port/add bridge=bridge-billas interface=veth-zerotier

# ==== 2. User API dengan policy sempit §17.6.5 ====
/user/group/add name=billing-api policy=api,read,write,test
/user/add name=billing-api group=billing-api password="GANTI-KUAT" address=172.29.18.2/32
/ip/service/set api disabled=no port=8728 address=172.29.18.2/32

# ==== 3. Firewall normatif §17.8.4 (urutan rule dijaga) ====
/ip/firewall/filter/add chain=input in-interface=wg-admin protocol=udp \
  dst-port=13231 action=accept comment="WireGuard admin"
/ip/firewall/filter/add chain=input src-address=172.29.18.2 protocol=tcp \
  dst-port=8728,8729 action=accept comment="Billas API ke router"
/ip/firewall/filter/add chain=input src-address=172.29.18.0/24 \
  action=drop comment="Container tidak ke layanan router lain"

/ip/firewall/filter/add chain=forward src-address=172.29.18.5 protocol=udp \
  dst-port=9993 action=accept comment="ZeroTier test UDP"
/ip/firewall/filter/add chain=forward src-address=172.29.18.0/24 \
  dst-address=192.168.88.0/24 action=drop comment="Container tidak ke LAN"
/ip/firewall/filter/add chain=forward src-address=172.29.18.0/24 \
  dst-address=10.99.0.0/24 action=drop comment="Container tidak ke WireGuard"
/ip/firewall/filter/add chain=forward src-address=172.29.18.0/24 \
  out-interface-list=WAN action=accept comment="Container outbound internet"
# Range pool PPPoE dan hotspot nyata ditambah drop yang sama polanya.

# ==== 4. WireGuard admin native §17.8.2 ====
/interface/wireguard/add name=wg-admin listen-port=13231 comment="Admin privat"
/ip/address/add address=10.99.0.1/24 interface=wg-admin
# public-key HP admin diisi dari kunci publik HP; private key tidak pernah masuk repo.
/interface/wireguard/peers/add interface=wg-admin \
  public-key="ISI-PUBLIC-KEY-HP" allowed-address=10.99.0.2/32 comment="HP admin"

/ip/firewall/nat/add chain=dstnat in-interface=wg-admin protocol=tcp \
  dst-port=8081 action=dst-nat to-addresses=172.29.18.2 to-ports=8080 \
  comment="Billas admin via WireGuard"
/ip/firewall/nat/add chain=dstnat in-interface=bridge-lan src-address=192.168.88.0/24 \
  protocol=tcp dst-port=8081 action=dst-nat to-addresses=172.29.18.2 to-ports=8080 \
  comment="Billas admin via LAN"

# ==== 5. Env list container (secret ditambah via terminal admin §17.6.6) ====
/container/envs/add list=billas-env key=APP_ENV value=production
/container/envs/add list=billas-env key=APP_URL value=https://billing.example.id
/container/envs/add list=billas-env key=TZ value=Asia/Jakarta
/container/envs/add list=billas-env key=DB_PATH value=/data/billas.db
/container/envs/add list=billas-env key=GOMEMLIMIT value=96MiB
/container/envs/add list=billas-env key=GOMAXPROCS value=2
/container/envs/add list=billas-env key=FEATURE_BURSTCALC value=true
/container/envs/add list=billas-env key=FEATURE_BURST_APPLY value=false
/container/envs/add list=billas-env key=BURST_APPLY_TRUSTED_CIDRS value="192.168.88.0/24,10.99.0.2/32,172.29.18.5/32"

# ==== 6. Mount dan container (tar amd64 dari CI §17.6.3) ====
/container/mounts/add list=billas-mounts src=disk2/billas-data dst=/data
/container/mounts/add list=zerotier-mounts src=disk2/billas/zerotier-data dst=/var/lib/zerotier-one

/container/add file=disk2/billas-v1.1.0-linux-amd64.tar interface=veth-billas \
  root-dir=disk2/billas-root tmpdir=disk2/tmp envlist=billas-env \
  mounts=billas-mounts logging=yes start-on-boot=yes \
  memory-high=128MiB memory-max=192MiB swap-max=0 comment=billas

/container/add file=disk2/cloudflared-2024.12.2-linux-amd64.tar interface=veth-cloudflared \
  root-dir=disk2/cloudflared-root tmpdir=disk2/tmp envlist=cloudflared-env \
  logging=yes start-on-boot=yes \
  memory-high=48MiB memory-max=96MiB swap-max=0 comment=billas-cloudflared

# Container ZeroTier dan Tailscale dibuat dengan pola §17.8.4 dan §17.7.4,
# start-on-boot=no, dimatikan saat tidak dipakai.

# ==== 7. Scheduler cron §17.6.8 ====
/system/scheduler/add name=billas-cron interval=1m \
  on-event="/tool/fetch url=\"http://172.29.18.2:8080/internal/cron/run\" http-method=post http-header-field=\"X-Cron-Token: GANTI-TOKEN\" output=none" \
  comment="Billas cron"
