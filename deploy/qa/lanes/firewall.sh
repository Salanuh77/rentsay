#!/bin/bash
set -euo pipefail
# The host keeps unrelated firewall rules. Each restore atomically replaces only this chain.
for v in 4 6; do
  if [[ $v == 4 ]]; then tool=iptables; dst=127.0.0.0/8; meta=169.254.169.254/32; else tool=ip6tables; dst=::1/128; meta=fd20:ce::254/128; fi
  {
    echo '*filter'; echo ':RENTSAY-LANES - [0:0]'; echo '-F RENTSAY-LANES'
    i=0
    for lane in api frontend acceptance; do
      uid=$(id -u "rentsay-$lane"); port=$((19231+i)); i=$((i+1))
      # On GCE the instance DNS resolver shares the metadata IP. Permit DNS only.
      if awk '$1=="nameserver" {print $2}' /etc/resolv.conf | grep -Fxq "${meta%/*}"; then
        for proto in udp tcp; do
          echo "-A RENTSAY-LANES -d $meta -p $proto --dport 53 -m owner --uid-owner $uid -j RETURN"
        done
      fi
      echo "-A RENTSAY-LANES -d $meta -m owner --uid-owner $uid -j REJECT"
      if [[ $(cat /usr/local/lib/rentsay-lanes/mode) == qa ]]; then
        echo "-A RENTSAY-LANES -d $dst -p tcp --dport $port -m owner ! --uid-owner $uid -j REJECT"
        echo "-A RENTSAY-LANES -d $dst -p tcp --dport $((port+100)) -m owner ! --uid-owner $uid -j REJECT"
      fi
    done
    echo COMMIT
  } | "$tool-restore" -w 10 --noflush
  "$tool" -w 10 -C OUTPUT -j RENTSAY-LANES 2>/dev/null || "$tool" -w 10 -I OUTPUT 1 -j RENTSAY-LANES
done
