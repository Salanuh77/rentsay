"""Render phased GKE manifests. Does not contact a cluster or read secrets."""
import argparse
from ipaddress import ip_network
from pathlib import Path
import re

HERE = Path(__file__).resolve().parent
DNS = re.compile(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?")
IMAGE = re.compile(r"[a-z0-9-]+-docker\.pkg\.dev/[a-z0-9.-]+/[a-z0-9._-]+/(?:[a-z0-9._-]+/)*[a-z0-9._-]+@sha256:([0-9a-f]{64})")


def render(go_image, web_image, host, pod_cidr, ip_name, active):
    go_ref = IMAGE.fullmatch(go_image)
    if not go_ref or not IMAGE.fullmatch(web_image):
        raise ValueError("Use Artifact Registry image references pinned by sha256 digest")
    if len(host) > 253 or "." not in host or not all(DNS.fullmatch(part) for part in host.split(".")):
        raise ValueError("A valid public DNS hostname is required")
    if not re.fullmatch(r"[a-z](?:[-a-z0-9]{0,61}[a-z0-9])?", ip_name):
        raise ValueError("A valid GCP global IPv4 resource name is required")
    subnet = ip_network(pod_cidr, strict=True)
    if subnet.version != 4 or subnet.prefixlen == 0:
        raise ValueError("Supply the cluster's IPv4 Pod secondary range")
    values = {"GO_IMAGE": go_image, "WEB_IMAGE": web_image, "HOST": host,
              "REVISION": go_ref[1][:16], "POD_CIDR": str(subnet), "IP_NAME": ip_name,
              "WORKERS": "1" if active else "0", "SUSPENDED": "false" if active else "true"}
    return {template.stem: re.sub(r"@@([A-Z_]+)@@", lambda m: values[m[1]], template.read_text())
            for template in sorted((HERE / "templates").glob("*.yaml.in"))}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("go-image", "web-image", "host", "pod-cidr", "ip-name"):
        parser.add_argument("--" + name, required=True)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--activate-jobs", action="store_true",
                        help="Enable the singleton worker and both Kubernetes schedules after cutover")
    args = parser.parse_args()
    try:
        files = render(args.go_image, args.web_image, args.host, args.pod_cidr, args.ip_name, args.activate_jobs)
    except ValueError as err:
        parser.error(str(err))
    args.output.mkdir(parents=True, exist_ok=True)
    for name, text in files.items():
        (args.output / name).write_text(text.rstrip() + "\n", encoding="utf-8")
    print(f"Rendered {len(files)} manifest files in {args.output}")


if __name__ == "__main__":
    main()
