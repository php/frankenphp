#!/usr/bin/env bash
# Computes a key that changes twice a day or whenever the latest release or one of its base images changes,
# and whether a previous run already handled it. Only HEAD requests are sent: Docker Hub doesn't count them as pulls.
set -euo pipefail

write_output() {
	if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
		echo "$1" >>"${GITHUB_OUTPUT}"
	else
		echo "$1"
	fi
}

main() {
	local tag tmp
	tag="$(gh release view --repo php/frankenphp --json tagName --jq '.tagName')"
	tmp="$(mktemp -d)"
	# shellcheck disable=SC2064 # tmp is local, expand it now
	trap "rm -rf '${tmp}'" EXIT
	git show "${tag}:docker-bake.hcl" >"${tmp}/docker-bake.hcl"

	local images=() image
	while IFS= read -r image; do
		images+=("${image}")
	done < <(
		docker buildx bake -f "${tmp}/docker-bake.hcl" --print 2>/dev/null |
			jq -r '[.target[].contexts // {} | .[] | select(startswith("docker-image://")) | sub("^docker-image://"; "")] | unique[]'
	)
	if [[ ${#images[@]} -eq 0 ]]; then
		echo "No base image found in docker-bake.hcl at ${tag}" >&2
		return 1
	fi
	# The full check resolves the PHP patch versions from the php:X.Y tags, which move separately
	for image in "${images[@]}"; do
		[[ "${image}" == php:* ]] && images+=("php:$(cut -d- -f1 <<<"${image#php:}")")
	done
	local unique=()
	while IFS= read -r image; do
		unique+=("${image}")
	done < <(printf '%s\n' "${images[@]}" | sort -u)
	images=("${unique[@]}")

	local repo scopes=() token
	for image in "${images[@]}"; do
		repo="${image%%:*}"
		[[ "${repo}" == */* ]] || repo="library/${repo}"
		scopes+=("scope=repository:${repo}:pull")
	done
	token="$(curl -fsS "https://auth.docker.io/token?service=registry.docker.io&$(printf '%s\n' "${scopes[@]}" | sort -u | paste -sd '&' -)" | jq -r '.token')"

	# The half-day forces a full check twice a day: it retries failed builds and ends deferrals after 12 hours
	local lines=("${tag}" "$(date -u +%F)-$((10#$(date -u +%H) / 12))") digest
	for image in "${images[@]}"; do
		repo="${image%%:*}"
		[[ "${repo}" == */* ]] || repo="library/${repo}"
		digest="$(curl -fsS --head \
			-H "Authorization: Bearer ${token}" \
			-H 'Accept: application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json' \
			"https://registry-1.docker.io/v2/${repo}/manifests/${image#*:}" |
			tr -d '\r' | awk -F': ' 'tolower($1) == "docker-content-digest" {print $2}')"
		if [[ -z "${digest}" ]]; then
			echo "No digest returned for ${image}" >&2
			return 1
		fi
		lines+=("${image}@${digest}")
	done

	local key known
	key="docker-base-$(printf '%s\n' "${lines[@]}" | sha256sum | awk '{print $1}')"
	# Fork pull requests can upload artifacts with any name: only trust those of main
	known=false
	if [[ -n "$(gh api --paginate "repos/${GITHUB_REPOSITORY:-php/frankenphp}/actions/artifacts?name=${key}&per_page=100" --jq '
		.artifacts[] | select((.expired | not) and .workflow_run.head_repository_id == .workflow_run.repository_id and .workflow_run.head_branch == "main") | .id
	')" ]]; then
		known=true
	fi
	write_output "key=${key}"
	write_output "known=${known}"
}

main "$@"
