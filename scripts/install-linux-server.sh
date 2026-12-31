#!/usr/bin/env bash
# Ubuntu 24.04 一键部署脚本：
#   1) 展示端 daily-digest-web.service（纯静态只读，默认 80 端口）
#   2) 控制端 daily-digest-admin.service（独立端口 9090 + ADMIN_TOKEN 鉴权）
#   3) 定时端 daily-digest-run.timer（每天 08:30 自动采集、周日周报、月末月报）
# 用法：sudo bash install-linux-server.sh [展示端口，默认 80] [每日更新时间，默认 08:30] [控制端端口，默认 9090]

set -euo pipefail

APP_DIR="/opt/daily-digest"
PORT="${1:-80}"
RUN_TIME="${2:-08:30}"
ADMIN_PORT="${3:-9090}"

echo "🚀 开始部署 Daily Digest 到 ${APP_DIR}（展示端:${PORT} | 控制端:${ADMIN_PORT} | 每日定时:${RUN_TIME}）..."

mkdir -p "${APP_DIR}/bin" "${APP_DIR}/data/daily" "${APP_DIR}/data/weekly" "${APP_DIR}/data/monthly" "${APP_DIR}/site" "${APP_DIR}/out" "${APP_DIR}/cache"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
[ -f "${SCRIPT_DIR}/daily-digest" ] && install -m 0755 "${SCRIPT_DIR}/daily-digest" "${APP_DIR}/bin/daily-digest"
[ -f "${SCRIPT_DIR}/daily-digest-linux-amd64" ] && install -m 0755 "${SCRIPT_DIR}/daily-digest-linux-amd64" "${APP_DIR}/bin/daily-digest"
[ -f "${SCRIPT_DIR}/config.json" ] && cp -f "${SCRIPT_DIR}/config.json" "${APP_DIR}/config.json"
[ -f "${SCRIPT_DIR}/config.example.json" ] && cp -f "${SCRIPT_DIR}/config.example.json" "${APP_DIR}/config.example.json"
[ -f "${SCRIPT_DIR}/.env" ] && install -m 0600 "${SCRIPT_DIR}/.env" "${APP_DIR}/.env"

for sub in daily weekly monthly; do
  if [ -d "${SCRIPT_DIR}/data/${sub}" ]; then
    cp -rn "${SCRIPT_DIR}/data/${sub}/." "${APP_DIR}/data/${sub}/" || true
  fi
done

if [ ! -f "${APP_DIR}/config.json" ] && [ -f "${APP_DIR}/config.example.json" ]; then
  cp "${APP_DIR}/config.example.json" "${APP_DIR}/config.json"
fi

# 确保 .env 里存在 ADMIN_TOKEN（未配置则自动生成一个强随机密码）
touch "${APP_DIR}/.env"
chmod 600 "${APP_DIR}/.env"
if ! grep -q "^ADMIN_TOKEN=" "${APP_DIR}/.env"; then
  GEN_TOKEN="$(head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  echo "ADMIN_TOKEN=${GEN_TOKEN}" >> "${APP_DIR}/.env"
fi

chmod +x "${APP_DIR}/bin/daily-digest"

# 设置北京时区
if command -v timedatectl >/dev/null 2>&1; then
  timedatectl set-timezone Asia/Shanghai || true
fi

# 检查展示端端口是否被占用
if ss -tlnp 2>/dev/null | grep -q ":${PORT}\b"; then
  echo "⚠️ 端口 ${PORT} 已被其他服务占用，展示端改用 8080 端口启动。"
  PORT="8080"
fi

PUB_IP="$(curl -s --max-time 3 ifconfig.me || echo '<YOUR_SERVER_IP>')"
PUBLIC_URL="http://${PUB_IP}"
if [ "${PORT}" != "80" ]; then
  PUBLIC_URL="http://${PUB_IP}:${PORT}"
fi

# 若 Ubuntu 开启 ufw，自动放行展示端与控制端端口
if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
  ufw allow "${PORT}/tcp" || true
  ufw allow "${ADMIN_PORT}/tcp" || true
fi

# 立即编译静态站与 Atom RSS
if ls "${APP_DIR}/data/daily/"*.json >/dev/null 2>&1; then
  (cd "${APP_DIR}" && ./bin/daily-digest build --config config.json)
fi

# 1. 公开展示端（纯静态只读）
cat >/etc/systemd/system/daily-digest-web.service <<EOF
[Unit]
Description=Daily AI Digest Public Static Viewer
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=${APP_DIR}
ExecStart=${APP_DIR}/bin/daily-digest serve --addr 0.0.0.0:${PORT} --site-dir ${APP_DIR}/site
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF

# 2. 独立私有控制端（需 ADMIN_TOKEN 鉴权）
cat >/etc/systemd/system/daily-digest-admin.service <<EOF
[Unit]
Description=Daily AI Digest Private Admin Console
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=${APP_DIR}
ExecStart=${APP_DIR}/bin/daily-digest admin --addr 0.0.0.0:${ADMIN_PORT} --config ${APP_DIR}/config.json --data-dir ${APP_DIR}/data --site-dir ${APP_DIR}/site --out-dir ${APP_DIR}/out --public-url ${PUBLIC_URL}
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF

# 3. 每日自动运行任务（周日自动周报，月末自动月报）
cat >/etc/systemd/system/daily-digest-run.service <<EOF
[Unit]
Description=Daily AI Digest Scheduled Runner
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
WorkingDirectory=${APP_DIR}
ExecStart=${APP_DIR}/bin/daily-digest run --config ${APP_DIR}/config.json --force
EOF

# 4. 每日定时触发器
cat >/etc/systemd/system/daily-digest-run.timer <<EOF
[Unit]
Description=Run Daily AI Digest every morning at ${RUN_TIME}

[Timer]
OnCalendar=*-*-* ${RUN_TIME}:00
Persistent=true

[Install]
WantedBy=timers.target
EOF

systemctl daemon-reload
systemctl enable --now daily-digest-web.service
systemctl enable --now daily-digest-admin.service
systemctl enable --now daily-digest-run.timer

ADMIN_TOK_DISPLAY="$(grep '^ADMIN_TOKEN=' "${APP_DIR}/.env" | tail -n1 | cut -d= -f2-)"
echo ""
echo "✅ 展示端 + 独立控制端 + 每日定时任务 全部部署完成！"
echo "   🌐 公开展示端（只读）：${PUBLIC_URL}"
echo "   🎛️ 私有控制端（操作台）：http://${PUB_IP}:${ADMIN_PORT}  （需在阿里云防火墙放行 TCP ${ADMIN_PORT}）"
echo "   🔑 控制端登录密码 ADMIN_TOKEN：${ADMIN_TOK_DISPLAY}"
echo "   ⏰ 每日定时状态：systemctl list-timers daily-digest-run.timer"
