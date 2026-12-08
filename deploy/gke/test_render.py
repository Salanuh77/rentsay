"""Offline invariants; install PyYAML 6 to run with python -m unittest discover."""
import unittest

import yaml
from render import render

GO = "us-central1-docker.pkg.dev/example/releases/backend@sha256:" + "a" * 64
WEB = "us-central1-docker.pkg.dev/example/releases/web@sha256:" + "b" * 64


def resources(active=False):
    files = render(GO, WEB, "rentsay.example.org", "10.72.0.0/16", "rentsay-edge", active)
    return {(r["kind"], r["metadata"]["name"]): r
            for value in files.values() for r in yaml.safe_load_all(value)}


class Manifests(unittest.TestCase):
    def test_validation(self):
        for bad in ("gcr.io/example/backend:latest", "bad\nregistry", GO[:-1]):
            with self.assertRaises(ValueError):
                render(bad, WEB, "rentsay.example.org", "10.4.0.0/16", "rentsay-edge", False)
        with self.assertRaises(ValueError):
            render(GO, WEB, "rentsay.example.org", "0.0.0.0/0", "rentsay-edge", True)

    def test_release_boundary_and_scheduler(self):
        for active in (False, True):
            r = resources(active)
            job = r["Job", "rentsay-migrate-" + "a"*16]["spec"]["template"]["spec"]["containers"][0]
            self.assertEqual(job["command"], ["/usr/local/bin/migrate", "-apply-grants"])
            self.assertEqual(job["env"][0]["valueFrom"]["secretKeyRef"]["name"], "rentsay-owner-db")
            worker = r["Deployment", "rentsay-worker"]["spec"]
            self.assertEqual(worker["replicas"], int(active))
            self.assertEqual(worker["strategy"]["type"], "Recreate")
            self.assertIn("-external-nyc-scheduler", worker["template"]["spec"]["containers"][0]["command"])
            for name, executable in (("rentsay-nyc", "import-nyc-owners"), ("rentsay-violations", "import-minneapolis-violations")):
                cron = r["CronJob", name]["spec"]
                self.assertEqual(cron["suspend"], not active)
                self.assertEqual((cron["concurrencyPolicy"], cron["timeZone"]), ("Forbid", "Etc/UTC"))
                job = cron["jobTemplate"]["spec"]["template"]["spec"]["containers"][0]
                self.assertEqual(job["command"][0], "/usr/local/bin/" + executable)
                self.assertEqual(job["env"][0]["valueFrom"]["secretKeyRef"]["name"], "rentsay-worker-db")
                if name == "rentsay-nyc":
                    self.assertIn("-if-due", job["command"])

    def test_edge_and_scaling(self):
        r = resources()
        ingress = r["Ingress", "rentsay-web"]["spec"]["rules"][0]
        self.assertEqual(ingress["host"], "rentsay.example.org")
        self.assertEqual(ingress["http"]["paths"][0]["backend"]["service"]["name"], "rentsay-web")
        for tier in ("web", "api"):
            name = "rentsay-" + tier
            self.assertEqual(r["Service", name]["spec"]["type"], "ClusterIP")
            self.assertEqual(r["HorizontalPodAutoscaler", name]["spec"]["scaleTargetRef"]["name"], name)
        self.assertNotIn(("HorizontalPodAutoscaler", "rentsay-worker"), r)
        self.assertEqual(r["BackendConfig", "rentsay-web"]["spec"]["customRequestHeaders"]["headers"],
                         ["X-Forwarded-For:{client_ip_address}"])
        for (kind,name), v in r.items():
            if kind == "Namespace":
                continue
            self.assertEqual(v["metadata"]["namespace"], "rentsay")
            self.assertNotIn("@@", str(v))
            if kind in ("Deployment","Job"):
                pod = v["spec"]["template"]["spec"]
                self.assertFalse(pod["automountServiceAccountToken"])
                self.assertTrue(pod["containers"][0]["securityContext"]["runAsNonRoot"])
            if kind != "Job":
                self.assertNotIn("rentsay-owner-db", str(v))


if __name__ == "__main__":
    unittest.main()
