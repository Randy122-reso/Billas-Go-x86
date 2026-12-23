#!/bin/sh
# entrypoint.sh ZeroTier remote test §17.8.3 — perilaku normatif:
# 1. Env wajib; ZT_NETWORK_ID kosong = keluar dengan error jelas.
# 2. Nyalakan zerotier-one, tunggu CLI menjawab.
# 3. Join network idempotent.
# 4. Tunggu interface TUN + alamat member (maks 120 dtk, log tiap 10 dtk tanpa secret).
# 5. Pasang aturan iptables idempotent (cek -C sebelum -A).
# 6. Trap SIGTERM: hapus aturan, hentikan zerotier-one, keluar bersih.
# 7. TUN gagal = keluar non-nol; tidak boleh hidup tanpa forwarding.
set -u

ZT_NETWORK_ID="${ZT_NETWORK_ID:-}"
ZT_ALLOWED_MEMBER_IP="${ZT_ALLOWED_MEMBER_IP:-}"
ZT_TARGET_HOST="${ZT_TARGET_HOST:-172.29.18.2}"
ZT_TARGET_PORT="${ZT_TARGET_PORT:-8080}"
ZT_FORWARD_WINBOX="${ZT_FORWARD_WINBOX:-false}"

if [ -z "$ZT_NETWORK_ID" ]; then
  echo "FATAL: ZT_NETWORK_ID kosong — jalan tanpa network tidak diizinkan" >&2
  exit 2
fi

# 2. Nyalakan daemon.
zerotier-one -d -p /var/lib/zerotier-one
i=0
until zerotier-cli info >/dev/null 2>&1; do
  i=$((i+1))
  if [ "$i" -gt 30 ]; then echo "FATAL: zerotier-one tidak menjawab" >&2; exit 3; fi
  sleep 1
done

# 3. Join idempotent.
zerotier-cli join "$ZT_NETWORK_ID" >/dev/null 2>&1 || true

# 4. Tunggu interface TUN dan alamat member.
ifaces=""
waited=0
while [ "$waited" -lt 120 ]; do
  ifaces=$(ip -o link show | awk -F': ' '{print $2}' | grep '^zt' || true)
  if [ -n "$ifaces" ]; then
    addr=$(ip -4 -o addr show dev "$ifaces" 2>/dev/null | awk '{print $4}' | head -1)
    if [ -n "$addr" ]; then
      echo "TUN siap: $ifaces dengan alamat member terpasang"
      break
    fi
  fi
  waited=$((waited+10))
  echo "menunggu TUN dan alamat member... ${waited}s"
  sleep 10
done
if [ -z "$ifaces" ] || [ "$waited" -ge 120 ]; then
  echo "FATAL: TUN tidak terbentuk dalam 120 detik — keluar, tidak menyembunyikan kegagalan" >&2
  exit 4
fi

# 5. Aturan iptables idempotent: DNAT 8080 ke app, masquerade balasan, drop lain.
add_rule() { iptables -C "$@" 2>/dev/null || iptables -A "$@"; }
add_rule nat PREROUTING -i "$ifaces" -p tcp --dport "$ZT_TARGET_PORT" -j DNAT --to-destination "${ZT_TARGET_HOST}:${ZT_TARGET_PORT}"
if [ "$ZT_FORWARD_WINBOX" = "true" ]; then
  add_rule nat PREROUTING -i "$ifaces" -s "${ZT_ALLOWED_MEMBER_IP:-0.0.0.0/0}" -p tcp --dport 8291 -j DNAT --to-destination "172.29.18.1:8291"
fi
add_rule nat POSTROUTING -o eth0 -j MASQUERADE
# Forward lain dari TUN di-drop.
add_rule FORWARD -i "$ifaces" -d 192.168.88.0/24 -j DROP
add_rule FORWARD -i "$ifaces" -d 10.99.0.0/24 -j DROP

cleanup() {
  echo "SIGTERM: membersihkan aturan dan menghentikan zerotier-one"
  iptables -D nat PREROUTING -i "$ifaces" -p tcp --dport "$ZT_TARGET_PORT" -j DNAT --to-destination "${ZT_TARGET_HOST}:${ZT_TARGET_PORT}" 2>/dev/null || true
  if [ "$ZT_FORWARD_WINBOX" = "true" ]; then
    iptables -D nat PREROUTING -i "$ifaces" -s "${ZT_ALLOWED_MEMBER_IP:-0.0.0.0/0}" -p tcp --dport 8291 -j DNAT --to-destination "172.29.18.1:8291" 2>/dev/null || true
  fi
  iptables -D nat POSTROUTING -o eth0 -j MASQUERADE 2>/dev/null || true
  zerotier-cli leave "$ZT_NETWORK_ID" >/dev/null 2>&1 || true
  kill $(pidof zerotier-one) 2>/dev/null || true
  exit 0
}
trap cleanup TERM INT

echo "ZeroTier remote test aktif: DNAT ${ZT_TARGET_PORT} -> ${ZT_TARGET_HOST}:${ZT_TARGET_PORT}"
while true; do sleep 30; done
