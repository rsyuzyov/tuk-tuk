import json
import urllib.request
import ssl

SERVER = "https://srv-gate.sts.local:4081"
USERNAME = "agent"
PASSWORD = "1qaz2wsX3edc4rfV"

CTX = ssl._create_unverified_context()
COOKIE_JAR = None


def call_method(method, params=None, token=None):
    global COOKIE_JAR

    if params is None:
        params = {}

    data = {
        "jsonrpc": "2.0",
        "id": 1,
        "method": method,
        "params": params,
    }

    req = urllib.request.Request(
        url=f"{SERVER}/admin/api/jsonrpc",
        data=json.dumps(data).encode("utf-8"),
        headers={"Content-Type": "application/json"},
    )

    if token:
        req.add_header("X-Token", token)

    if COOKIE_JAR:
        req.add_header("Cookie", COOKIE_JAR)

    with urllib.request.urlopen(req, context=CTX) as resp:
        set_cookie = resp.headers.get("Set-Cookie")
        if set_cookie:
            COOKIE_JAR = set_cookie.split(";", 1)[0]

        body = resp.read().decode("utf-8")
        return json.loads(body)


def login():
    params = {
        "userName": USERNAME,
        "password": PASSWORD,
        "application": {
            "name": "MyScript",
            "vendor": "Me",
            "version": "1.0",
        },
    }
    result = call_method("Session.login", params)
    print("DEBUG login:", json.dumps(result, indent=2, ensure_ascii=False))

    if "error" in result:
        raise RuntimeError(f"Login failed: {result['error']}")

    return result["result"]["token"]


def get_group_id_by_name(token, group_name):
    result = call_method("IpAddressGroups.getGroupList", {}, token)

    if "error" in result:
        raise RuntimeError(f"API error: {result['error']}")

    for g in result["result"]["groups"]:
        if g["name"] == group_name:
            return g["id"]
    raise ValueError(f"Group '{group_name}' not found")


def debug_ban_group_raw(token):
    group_id = get_group_id_by_name(token, "ban")

    result = call_method(
        "IpAddressGroups.get",
        {
            "query": {
                "conditions": [
                    {
                        "fieldName": "groupId",
                        "comparator": "Eq",
                        "value": group_id,
                    }
                ],
                "orderBy": [],
                "start": 0,
                "limit": 1000,
            }
        },
        token,
    )

    print("DEBUG ban group raw:", json.dumps(result, indent=2, ensure_ascii=False))


def add_ip_to_group(token, group_name, ip, description="added via API"):
    group_id = get_group_id_by_name(token, group_name)

    params = {
        "groups": [  # здесь снова groups, не list
            {
                "id": "",  # пусто, чтобы создать новый
                "groupId": group_id,
                "sharedId": "",
                "groupName": group_name,
                "description": description,
                "type": "Host",
                "enabled": True,
                "status": "StoreStatusClean",
                "host": ip,  # наш IP
                "addr1": "",
                "addr2": "",
                "childGroupId": "",
                "childGroupName": "",
            }
        ]
    }

    result = call_method("IpAddressGroups.create", params, token)
    print("DEBUG create:", json.dumps(result, indent=2, ensure_ascii=False))

    if "error" in result:
        raise RuntimeError(f"Create error: {result['error']}")

    if result["result"]["errors"]:
        raise RuntimeError(f"Create validation errors: {result['result']['errors']}")

    return result["result"]["result"][0]["id"]


def commit_config(token):
    # общий коммит конфигурации
    result = call_method("Config.save", {}, token)
    print("DEBUG Config.save:", json.dumps(result, indent=2, ensure_ascii=False))
    if "error" in result:
        raise RuntimeError(f"Config.save error: {result['error']}")


def apply_ip_groups(token):
    result = call_method("IpAddressGroups.apply", {}, token)
    print(
        "DEBUG IpAddressGroups.apply:", json.dumps(result, indent=2, ensure_ascii=False)
    )
    if "error" in result:
        raise RuntimeError(f"Apply error: {result['error']}")


def delete_ip_from_group_by_id(token, entry_id):
    params = {"list": [{"id": entry_id}]}
    result = call_method("IpAddressGroups.remove", params, token)
    print("DEBUG remove:", json.dumps(result, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    token = login()

    new_id = add_ip_to_group(token, "ban", "1.2.3.4")
    print("NEW ITEM ID:", new_id)

    apply_ip_groups(token)

    debug_ban_group_raw(token)
