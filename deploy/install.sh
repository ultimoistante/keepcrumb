#!/bin/sh
# Installs or upgrades keepcrumb on Debian (systemd) or Alpine (OpenRC),
# building from this checkout. Safe to run again: configuration, secrets and
# data are never overwritten.
#
# Usage: sudo ./deploy/install.sh [--url https://notes.example.com]
set -eu

PREFIX=/opt/keepcrumb
ETC=/etc/keepcrumb
ENV_FILE=$ETC/keepcrumb.env
DATA=/var/lib/keepcrumb
LOG_DIR=/var/log/keepcrumb
BACKUPS=/var/backups/keepcrumb
SVC_USER=keepcrumb

SRC=$(cd "$(dirname "$0")/.." && pwd)
URL=""

say() { printf '==> %s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

usage() { sed -n '2,6s/^# \{0,1\}//p' "$0"; }

while [ $# -gt 0 ]; do
    case $1 in
        --url) [ $# -ge 2 ] || die "--url needs a value"; URL=$2; shift 2 ;;
        --url=*) URL=${1#--url=}; shift ;;
        -h|--help) usage; exit 0 ;;
        *) die "unknown option: $1" ;;
    esac
done

case $URL in
    "") ;;
    *[!A-Za-z0-9.:/_\[\]-]*) die "--url contains unexpected characters" ;;
    http://*|https://*) ;;
    *) die "--url must start with http:// or https://" ;;
esac

[ "$(id -u)" -eq 0 ] || die "run as root"
[ -f "$SRC/backend/go.mod" ] && [ -f "$SRC/frontend/package.json" ] || die "run from a keepcrumb checkout"
[ -r /etc/os-release ] || die "/etc/os-release not found"
. /etc/os-release
case "$ID ${ID_LIKE:-}" in
    *alpine*) DISTRO=alpine ;;
    *debian*) DISTRO=debian ;;
    *) die "unsupported distribution: $ID (Debian or Alpine only)" ;;
esac

# ── Build dependencies ───────────────────────────────────────────────────────
say "installing packages ($DISTRO)"
if [ "$DISTRO" = debian ]; then
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -q
    apt-get install -y -q --no-install-recommends ca-certificates curl gcc libc6-dev nodejs npm
else
    apk add --no-cache ca-certificates curl gcc musl-dev nodejs npm openrc logrotate
fi

node -e 'process.exit(Number(process.versions.node.split(".")[0]) >= 18 ? 0 : 1)' \
    || die "Node.js 18 or newer is required, found $(node -v)"

WORK=$(mktemp -d /var/tmp/keepcrumb-build.XXXXXX)
trap 'rm -rf "$WORK"' EXIT
trap 'exit 1' INT TERM

# go_ok: a Go that can fetch the toolchain required by go.mod (1.21 or newer).
go_ok() {
    command -v go >/dev/null 2>&1 || return 1
    v=$(cd / && GOTOOLCHAIN=local go env GOVERSION 2>/dev/null) || return 1
    v=${v#go}
    major=${v%%.*}
    minor=${v#*.}
    minor=${minor%%[!0-9]*}
    [ "$major" -gt 1 ] || [ "${minor:-0}" -ge 21 ]
}

if ! go_ok; then
    if [ "$DISTRO" = debian ]; then
        apt-get install -y -q --no-install-recommends golang-go || true
    else
        apk add --no-cache go || true
    fi
fi
if ! go_ok; then
    want=$(awk '$1 == "go" { print $2; exit }' "$SRC/backend/go.mod")
    case $(uname -m) in
        x86_64) arch=amd64 ;;
        aarch64) arch=arm64 ;;
        armv7l|armv6l) arch=armv6l ;;
        *) die "unsupported architecture: $(uname -m)" ;;
    esac
    tarball=go$want.linux-$arch.tar.gz
    say "distribution Go is too old, downloading $tarball from dl.google.com"
    curl -fsSL -o "$WORK/$tarball" "https://dl.google.com/go/$tarball"
    sum=$(curl -fsSL "https://dl.google.com/go/$tarball.sha256")
    echo "$sum  $WORK/$tarball" | sha256sum -c - >/dev/null || die "checksum mismatch for $tarball"
    tar -C "$WORK" -xzf "$WORK/$tarball"
    PATH=$WORK/go/bin:$PATH
    export PATH
fi

# ── Build (in a scratch copy: the checkout stays untouched) ──────────────────
mkdir -p "$WORK/backend" "$WORK/frontend"
cp "$SRC"/backend/*.go "$SRC"/backend/go.mod "$SRC"/backend/go.sum "$WORK/backend/"
for d in config database handlers internal middleware models server utils vault; do
    cp -R "$SRC/backend/$d" "$WORK/backend/"
done
for f in src static package.json package-lock.json svelte.config.js vite.config.ts \
    tailwind.config.js postcss.config.js tsconfig.json; do
    cp -R "$SRC/frontend/$f" "$WORK/frontend/"
done

say "building the backend"
(
    cd "$WORK/backend"
    GOTOOLCHAIN=auto GOPATH="$WORK/gopath" GOCACHE="$WORK/gocache" GOFLAGS=-modcacherw \
        CGO_ENABLED=1 CGO_CFLAGS="-Wno-discarded-qualifiers" \
        go build -trimpath -ldflags="-s -w" -o "$WORK/keepcrumb" .
)

say "building the web frontend"
(
    cd "$WORK/frontend"
    npm ci --no-audit --no-fund --cache "$WORK/npmcache"
    npm run build
)
[ -f "$WORK/frontend/build/index.html" ] || die "frontend build produced no index.html"

# ── System user and directories ──────────────────────────────────────────────
if ! id "$SVC_USER" >/dev/null 2>&1; then
    say "creating system user $SVC_USER"
    if [ "$DISTRO" = debian ]; then
        useradd --system --user-group --home-dir "$DATA" --no-create-home \
            --shell /usr/sbin/nologin "$SVC_USER"
    else
        addgroup -S "$SVC_USER" 2>/dev/null || true
        adduser -S -D -H -h "$DATA" -s /sbin/nologin -G "$SVC_USER" "$SVC_USER"
    fi
fi
install -d -m 755 "$PREFIX" "$PREFIX/bin"
install -d -m 750 -o root -g "$SVC_USER" "$ETC"
install -d -m 750 -o "$SVC_USER" -g "$SVC_USER" "$DATA" "$DATA/attachments" "$LOG_DIR"

# ── Stop and back up before touching an existing installation ────────────────
have_systemd() { [ -d /run/systemd/system ]; }
if [ "$DISTRO" = debian ]; then
    if have_systemd && systemctl is-active --quiet keepcrumb; then
        say "stopping the running service"
        systemctl stop keepcrumb
    fi
elif [ -x /etc/init.d/keepcrumb ] && rc-service keepcrumb status >/dev/null 2>&1; then
    say "stopping the running service"
    rc-service keepcrumb stop
fi

db=$DATA/keepcrumb.db
if [ -f "$ENV_FILE" ]; then
    configured=$(sed -n 's/^DB_PATH=//p' "$ENV_FILE" | tail -n 1)
    db=${configured:-$db}
fi
if [ -f "$db" ]; then
    dest=$BACKUPS/$(date +%Y%m%d-%H%M%S)
    install -d -m 700 "$BACKUPS" "$dest"
    cp -p "$db"* "$dest/"
    if [ -f "$ENV_FILE" ]; then cp -p "$ENV_FILE" "$dest/"; fi
    say "database and configuration backed up to $dest (attachments are not copied)"
fi

# ── Install ──────────────────────────────────────────────────────────────────
say "installing into $PREFIX"
install -m 755 "$WORK/keepcrumb" "$PREFIX/bin/keepcrumb"
rm -rf "$PREFIX/web.new" "$PREFIX/web.old"
cp -R "$WORK/frontend/build" "$PREFIX/web.new"
chmod -R u=rwX,go=rX "$PREFIX/web.new"
[ -d "$PREFIX/web" ] && mv "$PREFIX/web" "$PREFIX/web.old"
mv "$PREFIX/web.new" "$PREFIX/web"
rm -rf "$PREFIX/web.old"

secret() { head -c 48 /dev/urandom | base64 | tr -d '\n'; }

if [ -f "$ENV_FILE" ]; then
    say "keeping existing $ENV_FILE"
    [ -z "$URL" ] || say "--url ignored: edit FRONTEND_URL in $ENV_FILE instead"
else
    say "writing $ENV_FILE with new secrets"
    (
        umask 027
        cat >"$ENV_FILE" <<CONF
# keepcrumb configuration. Plain KEY=value lines, no spaces around "=".
# Restart after editing: keepcrumbctl restart

# Secrets. BACK UP VAULT_PEPPER: if it is lost or changed, every secret note
# becomes permanently unreadable.
JWT_SECRET=$(secret)
VAULT_PEPPER=$(secret)

# Public address of the application, as typed in the browser.
FRONTEND_URL=${URL:-http://localhost:8080}

# Listen only locally: the reverse proxy on this host terminates TLS.
# If the proxy runs on another machine, set LISTEN_ADDR to this host's LAN
# address and TRUSTED_PROXIES to the proxy's address, and firewall the port.
LISTEN_ADDR=127.0.0.1
PORT=8080
TRUSTED_PROXIES=127.0.0.1/32,::1/128
COOKIE_SECURE=true

DB_PATH=$DATA/keepcrumb.db
ATTACHMENTS_DIR=$DATA/attachments
WEB_DIR=$PREFIX/web
MAX_UPLOAD_MB=50
CONF
    )
fi
chown root:"$SVC_USER" "$ENV_FILE"
chmod 640 "$ENV_FILE"

install -d -m 755 /usr/local/sbin
install -m 755 "$SRC/deploy/keepcrumbctl" /usr/local/sbin/keepcrumbctl

# ── Service ──────────────────────────────────────────────────────────────────
if [ "$DISTRO" = debian ]; then
    install -d -m 755 /etc/systemd/system
    install -m 644 "$SRC/deploy/debian/keepcrumb.service" /etc/systemd/system/keepcrumb.service
    if ! have_systemd; then
        say "systemd is not running here: service installed but not enabled or started"
        exit 0
    fi
    systemctl daemon-reload
    systemctl enable --quiet keepcrumb
else
    install -m 755 "$SRC/deploy/alpine/keepcrumb.initd" /etc/init.d/keepcrumb
    install -d -m 755 /etc/logrotate.d
    install -m 644 "$SRC/deploy/alpine/keepcrumb.logrotate" /etc/logrotate.d/keepcrumb
    rc-update add keepcrumb default >/dev/null
    # logrotate is run by cron.
    rc-update add crond default >/dev/null 2>&1 || true
    rc-service crond start >/dev/null 2>&1 || true
fi

say "starting the service"
/usr/local/sbin/keepcrumbctl restart
/usr/local/sbin/keepcrumbctl wait || die "the service did not answer; see: keepcrumbctl logs"

say "keepcrumb is running"
/usr/local/sbin/keepcrumbctl token
