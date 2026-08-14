#!/usr/bin/env bash
set -eu

dappy_script_dir=$(cd -- "$(dirname -- "$0")" && pwd)
dappy_repo_dir=$(cd -- "$dappy_script_dir/.." && pwd)
cd "$dappy_repo_dir"

dappy_stop_containers() {
	podman compose stop app ldap >/dev/null 2>&1 || true
}

trap dappy_stop_containers EXIT
trap 'exit 130' INT TERM

podman compose build
podman compose up -d ldap

echo "Waiting for the directory health check. The first start can take about one minute."
dappy_max_attempts=90
dappy_attempt=1
while [ "$dappy_attempt" -le "$dappy_max_attempts" ]; do
	dappy_health_state=$(podman inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}missing{{end}}' dappy_ldap_1 2>/dev/null || true)
	case "$dappy_health_state" in
		healthy)
			break
			;;
		unhealthy)
			echo "The directory container is unhealthy." >&2
			podman compose logs --no-color --tail=80 ldap >&2
			exit 1
			;;
	esac
	if ! podman inspect --format '{{.State.Running}}' dappy_ldap_1 2>/dev/null | grep -q '^true$'; then
		echo "The directory container stopped before it became healthy." >&2
		podman compose logs --no-color --tail=80 ldap >&2
		exit 1
	fi
	if [ "$dappy_attempt" -eq "$dappy_max_attempts" ]; then
		echo "The directory container did not become healthy within 180 seconds." >&2
		podman compose logs --no-color --tail=80 ldap >&2
		exit 1
	fi
	sleep 2
	dappy_attempt=$((dappy_attempt + 1))
done

echo "The directory is healthy. Starting Dappy."
podman compose up --no-deps app
