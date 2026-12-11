#!/usr/bin/env python3
"""Checks rendered Helm manifests against the Pod Security Standard "restricted".

Usage: helm template ... | python3 deploy/helm/check-pss.py
Exits non-zero and lists every violation.
"""
import sys

import yaml

fehler = []
for doc in yaml.safe_load_all(sys.stdin):
    if not doc or doc.get("kind") not in ("Deployment", "StatefulSet", "DaemonSet", "Job", "CronJob", "Pod"):
        continue
    name = f'{doc["kind"]}/{doc["metadata"]["name"]}'
    spec = doc["spec"]
    if doc["kind"] == "CronJob":
        spec = spec["jobTemplate"]["spec"]
    pod = spec if doc["kind"] == "Pod" else spec["template"]["spec"]
    psc = pod.get("securityContext", {})
    for k in ("hostNetwork", "hostPID", "hostIPC"):
        if pod.get(k):
            fehler.append(f"{name}: {k} ist gesetzt")
    for v in pod.get("volumes", []):
        if "hostPath" in v:
            fehler.append(f"{name}: hostPath-Volume {v['name']}")
    if pod.get("automountServiceAccountToken") is not False:
        fehler.append(f"{name}: automountServiceAccountToken nicht false")
    for c in pod.get("initContainers", []) + pod.get("containers", []):
        cn = f"{name}/{c['name']}"
        sc = c.get("securityContext", {})
        def eff(k):
            return sc.get(k, psc.get(k))
        if eff("runAsNonRoot") is not True:
            fehler.append(f"{cn}: runAsNonRoot nicht true")
        if sc.get("allowPrivilegeEscalation") is not False:
            fehler.append(f"{cn}: allowPrivilegeEscalation nicht false")
        if sc.get("privileged"):
            fehler.append(f"{cn}: privileged")
        if "ALL" not in (sc.get("capabilities", {}).get("drop") or []):
            fehler.append(f"{cn}: capabilities.drop enthält nicht ALL")
        if (sc.get("capabilities", {}).get("add") or []) not in ([], ["NET_BIND_SERVICE"]):
            fehler.append(f"{cn}: zusätzliche Capabilities")
        seccomp = (sc.get("seccompProfile") or psc.get("seccompProfile") or {}).get("type")
        if seccomp not in ("RuntimeDefault", "Localhost"):
            fehler.append(f"{cn}: seccompProfile nicht RuntimeDefault")
        if sc.get("readOnlyRootFilesystem") is not True:
            fehler.append(f"{cn}: readOnlyRootFilesystem nicht true (Härtung über PSS hinaus)")
        if "@sha256:" not in c.get("image", "") and ":" not in c.get("image", "").split("/")[-1]:
            fehler.append(f"{cn}: Image ohne Tag/Digest")

for f in fehler:
    print("PSS:", f)
print(f"Pod Security Standard 'restricted': {len(fehler)} Abweichungen")
sys.exit(1 if fehler else 0)
