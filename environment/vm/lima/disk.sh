#!/usr/bin/env sh

# Steps:
# 1. Check if directory is already mounted, if yes, skip setup
# 2. Idenify disk e.g. /dev/vdb or /dev/vdc
# 3. Format disk with ext4 if not already formatted
# 4. Label disk with instance id
# 5. Mount disk

DISK_LABEL="lima-{{ .InstanceId }}"
MOUNT_POINT="/mnt/${DISK_LABEL}"

# Detect the disk to use e.g. /dev/vdb or /dev/vdc
DISK="/dev/vdb"
if df -h /mnt/lima-cidata/ | tail -n +2 | grep '^/dev/vdb'; then
	DISK="/dev/vdc"
fi
DISK_PART="${DISK}1"

# Check current mount state before touching the disk.
if findmnt --noheadings --source "$DISK_PART" --target "$MOUNT_POINT" >/dev/null 2>&1; then
	echo "Disk already mounted, skipping setup."
	exit 0
fi

if findmnt --noheadings --target "$MOUNT_POINT" >/dev/null 2>&1; then
	echo "Unexpected disk at mount point."
	exit 1
fi

{{ if .Format }}
# Never format a disk that may hold data. blkid exits with 2 when nothing is found,
# any other failure means that the state of the disk cannot be determined.
BLKID_STATUS=0
DISK_FSTYPE="$(blkid -o value -s TYPE "$DISK_PART" 2>/dev/null)" || BLKID_STATUS=$?
if [ -n "$DISK_FSTYPE" ]; then
	echo "Disk already formatted with $DISK_FSTYPE, skipping format."
elif [ "$BLKID_STATUS" -eq 0 ] || [ "$BLKID_STATUS" -eq 2 ]; then
	echo 'type=83' | sudo sfdisk "$DISK"
	mkfs.ext4 "$DISK_PART"
	e2label "$DISK_PART" "$DISK_LABEL"
else
	echo "Unable to determine the state of the disk, skipping format."
fi
{{ end }}

# mount disk
mkdir -p "$MOUNT_POINT"
mount "$DISK_PART" "$MOUNT_POINT"
