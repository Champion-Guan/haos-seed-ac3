#!/usr/bin/env bash
# SEED AC3 beta2: fetch an extra preload image (add-on / Core helper)
# as an OCI archive tar into the hassio images dir, so
# create-data-partition.sh docker-loads it into the data partition.
# Usage: fetch-extra-image.sh <full-image-ref> <dl_dir> <dst_dir>
set -e
set -u
set -o pipefail

full_image_name=$1
dl_dir=$2
dst_dir=$3

image_digest=$(skopeo inspect --override-arch arm64 "docker://${full_image_name}" | jq -r '.Digest')
image_name="${full_image_name%:*}"
image_file_name="${full_image_name//[:\/]/_}@${image_digest//[:\/]/_}"
image_file_path="${dl_dir}/${image_file_name}.tar"
dst_image_file_path="${dst_dir}/${image_file_name}.tar"

(
	flock --verbose 3
	if [ ! -f "${image_file_path}" ]; then
		echo "Fetching extra preload image: ${full_image_name} (digest ${image_digest})"
		skopeo copy --override-arch arm64 \
			"docker://${image_name}@${image_digest}" \
			"oci-archive:${image_file_path}:${full_image_name}"
	else
		echo "Skipping download of existing image: ${full_image_name}"
	fi
	# 硬链接优先：预载 tar 在 dl 缓存与 images 目录各一份，
	# beta2 合计约 1.9GB 双份占盘；跨挂载硬链接失败才复制。
	ln -f "${image_file_path}" "${dst_image_file_path}" 2>/dev/null \
		|| cp "${image_file_path}" "${dst_image_file_path}"
) 3>"${image_file_path}.lock"
