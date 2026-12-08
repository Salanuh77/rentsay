"""Exercise public reads and restricted SQL roles in CI's freshly created Compose stack."""
from http.cookiejar import CookieJar
from urllib.request import HTTPCookieProcessor, Request, build_opener
import json
import os
from pathlib import Path


def main():
    if os.environ.get("GITHUB_ACTIONS") != "true":
        raise SystemExit("Run in the disposable Compose CI job.")
    api = build_opener(HTTPCookieProcessor(CookieJar()))
    settings = dict(line.split("=", 1) for line in Path(".env").read_text().splitlines() if "=" in line)
    def call(path, method="GET", body=None, staff=False):
        headers = {"Content-Type":"application/json","Origin":"http://localhost:3000"}
        if staff:
            headers["Authorization"] = "Bearer " + settings["MODERATOR_TOKEN"]
        req = Request("http://localhost:3000/api/"+path, method=method,
                      data=json.dumps(body).encode() if body is not None else None, headers=headers)
        with api.open(req,timeout=20) as response:
            return json.load(response)
    assert call("health")["status"] == "ok"
    assert len(call("coverage")["items"]) == 50
    call("auth/register","POST",{"handle":"compose_tenant","password":"compose-only-test-passphrase"})
    submitted = call("submissions","POST",{
        "name":"Fixture Owner LLC","kind":"LLC","address":"108 Fixture Lane",
        "city":"Fixture City","state":"MD","zip":"21201","role":"owner",
        "details":"Synthetic evidence for isolated CI role validation."
    })
    assert submitted["status"] == "pending"
    approved = call(f"admin/submissions/{submitted['id']}","PATCH",
                    {"status":"approved","reason":"Fixture approval of the supplied records."},True)
    assert approved["status"] == "approved"
    profile = call(f"properties/{approved['property_id']}")
    assert profile["address"] == "108 Fixture Lane"
    assert any(x["name"] == "Fixture Owner LLC" for x in profile["relationships"])
    print("Compose tenant, staff and public property workflows passed.")


if __name__ == "__main__":
    main()
