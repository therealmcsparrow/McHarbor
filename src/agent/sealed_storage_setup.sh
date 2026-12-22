#!/bin/sh
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.

set -eu

ROOT=/var/lib/mcharbor-sealed
SIZE=1G
UNINSTALL=0
NAME=mcharbor-sealed
MARKER=.mcharbor-sealed

usage() {
    echo "usage: setup-tpm.sh [--root DIR] [--size SIZE] [--uninstall]"
    echo "  --root DIR    sealed root, the folder the encrypted volume is mounted at (default $ROOT)"
    echo "  --size SIZE   size of the encrypted container file, as truncate takes it (default $SIZE)"
    echo "  --uninstall   unmount and delete the encrypted volume and its crypttab and fstab lines"
}

die() {
    echo "setup-tpm.sh: $*" >&2
    exit 1
}

while [ $# -gt 0 ]; do
    case "$1" in
    --root)
        [ $# -ge 2 ] || die "--root needs a value"
        ROOT=$2
        shift 2
        ;;
    --size)
        [ $# -ge 2 ] || die "--size needs a value"
        SIZE=$2
        shift 2
        ;;
    --uninstall)
        UNINSTALL=1
        shift
        ;;
    -h | --help)
        usage
        exit 0
        ;;
    *)
        usage >&2
        die "unknown argument $1"
        ;;
    esac
done

case "$ROOT" in
/?*) ;;
*) die "--root must be an absolute path" ;;
esac
case "$ROOT" in
*[!A-Za-z0-9/._-]*) die "--root may only contain letters, digits and / . _ -" ;;
esac
case "$SIZE" in
*[!0-9KMGTkmgt]* | "") die "--size must look like 512M or 1G" ;;
esac

IMAGE="$ROOT.img"
MAPPER="/dev/mapper/$NAME"
CRYPT_LINE="$NAME $IMAGE - tpm2-device=auto,nofail,x-systemd.before=docker.service"
FSTAB_LINE="$MAPPER $ROOT ext4 defaults,nofail,x-systemd.before=docker.service 0 2"

[ "$(id -u)" -eq 0 ] || die "must run as root"

existing=$(awk -v n="$NAME" '$1 == n { print $2; exit }' /etc/crypttab 2>/dev/null || true)
if [ -n "$existing" ] && [ "$existing" != "$IMAGE" ]; then
    die "sealed storage is already set up from $existing; a host has one sealed root, use that root or run --uninstall with its --root first"
fi

remove_line() {
    file=$1
    pattern=$2
    [ -f "$file" ] || return 0
    if grep -q "$pattern" "$file"; then
        tmp=$(mktemp)
        grep -v "$pattern" "$file" >"$tmp" || true
        cat "$tmp" >"$file"
        rm -f "$tmp"
    fi
}

has_tpm_token() {
    cryptsetup luksDump "$IMAGE" 2>/dev/null | grep -q "systemd-tpm2"
}

mount_unit() {
    systemd-escape -p --suffix=mount "$ROOT"
}

if [ "$UNINSTALL" -eq 1 ]; then
    systemctl stop "$(mount_unit)" 2>/dev/null || umount "$ROOT" 2>/dev/null || true
    systemctl stop "systemd-cryptsetup@$NAME.service" 2>/dev/null || cryptsetup close "$NAME" 2>/dev/null || true
    remove_line /etc/crypttab "^$NAME "
    remove_line /etc/fstab "^$MAPPER "
    systemctl daemon-reload
    rm -f "$IMAGE"
    rmdir "$ROOT" 2>/dev/null || true
    echo "sealed storage removed from $ROOT"
    exit 0
fi

command -v systemd-cryptenroll >/dev/null 2>&1 || die "systemd-cryptenroll is not installed"
command -v cryptsetup >/dev/null 2>&1 || die "cryptsetup is not installed"
command -v mkfs.ext4 >/dev/null 2>&1 || die "mkfs.ext4 is not installed"
tpm_list=$(systemd-cryptenroll --tpm2-device=list 2>/dev/null || true)
[ -n "$tpm_list" ] || die "no TPM2 device found, TPM encryption is not available on this host"

umask 077
mkdir -p "$ROOT"
chmod 700 "$ROOT"

if [ -f "$IMAGE" ] && cryptsetup isLuks "$IMAGE" 2>/dev/null && ! has_tpm_token; then
    if mountpoint -q "$ROOT" && [ -f "$ROOT/$MARKER" ]; then
        die "$IMAGE holds a sealed root but has no TPM2 keyslot; refusing to rebuild it, run --uninstall first if that is intended"
    fi
    if grep -q "^$NAME " /etc/crypttab 2>/dev/null; then
        die "$IMAGE has no TPM2 keyslot but is listed in /etc/crypttab, so it may hold sealed data; refusing to rebuild it, run --uninstall first if that is intended"
    fi
    echo "setup-tpm.sh: $IMAGE has no TPM2 keyslot and was never put in service (an earlier run stopped half way), rebuilding it"
    if mountpoint -q "$ROOT"; then
        systemctl stop "$(mount_unit)" 2>/dev/null || umount "$ROOT" || die "could not unmount $ROOT, unmount it by hand and run this again"
    fi
    if [ -e "$MAPPER" ]; then
        systemctl stop "systemd-cryptsetup@$NAME.service" 2>/dev/null || cryptsetup close "$NAME" || die "could not close $MAPPER, close it by hand and run this again"
    fi
    rm -f "$IMAGE" || die "could not remove $IMAGE"
fi

if [ ! -f "$IMAGE" ]; then
    truncate -s "$SIZE" "$IMAGE"
    chmod 600 "$IMAGE"
fi

if ! cryptsetup isLuks "$IMAGE" 2>/dev/null; then
    keydir=$(mktemp -d /dev/shm/mcharbor-sealed.XXXXXX)
    trap 'rm -rf "$keydir"' EXIT
    keyfile="$keydir/key"
    head -c 64 /dev/urandom >"$keyfile"
    cryptsetup luksFormat --type luks2 --batch-mode --key-file "$keyfile" "$IMAGE"
    systemd-cryptenroll --tpm2-device=auto --tpm2-pcrs=7 --unlock-key-file="$keyfile" "$IMAGE"
    cryptsetup open --key-file "$keyfile" "$IMAGE" "$NAME"
    mkfs.ext4 -q -L "$NAME" "$MAPPER"
    cryptsetup close "$NAME"
    systemd-cryptenroll --wipe-slot=password --unlock-key-file="$keyfile" "$IMAGE"
    rm -rf "$keydir"
    trap - EXIT
fi

if ! grep -q "^$NAME " /etc/crypttab 2>/dev/null; then
    echo "$CRYPT_LINE" >>/etc/crypttab
fi
if ! grep -q "^$MAPPER " /etc/fstab 2>/dev/null; then
    echo "$FSTAB_LINE" >>/etc/fstab
fi
systemctl daemon-reload

systemctl start "systemd-cryptsetup@$NAME.service"
systemctl start "$(mount_unit)"

mountpoint -q "$ROOT" || die "$ROOT did not mount"
chmod 700 "$ROOT"
if [ ! -f "$ROOT/$MARKER" ]; then
    : >"$ROOT/$MARKER"
    chmod 600 "$ROOT/$MARKER"
fi

echo "sealed storage ready at $ROOT (unlocked by the TPM at boot, before docker.service)"
echo "the key lives only in this host's TPM: a replaced board or a cleared TPM loses the data"
