"""Associate API sections with the definitions and examples in the local contracts."""

import json
import shutil
from urllib.parse import urlsplit

from mmsdocs import ACCESS_KO, ROOT, companion, read, slug


API = ROOT / "docs/api"


def resolve(obj, root):
    if "$ref" not in obj:
        return obj
    node = root
    for part in obj["$ref"].removeprefix("#/").split("/"):
        node = node[part]
    return node


def references(obj):
    if isinstance(obj, list):
        for part in obj:
            yield from references(part)
    if isinstance(obj, dict):
        if "$ref" in obj:
            yield obj["$ref"].split("/")[-1]
        for part in obj.values():
            yield from references(part)


def views(op, api):
    def media(body, status):
        for mime, value in body["content"].items():
            schema = value.get("x-ndjson-item-schema", value["schema"])
            samples = {k: v["value"] for k, v in value.get("examples", {}).items()}
            if "example" in value:
                samples[""] = value["example"]
            yield {
                "status": status, "media": mime, "schema": schema,
                "headers": list(body.get("headers", {})), "description": body.get("description", ""),
                "required": body.get("required", False), "examples": samples,
            }
    if "requestBody" in op:
        yield from media(resolve(op["requestBody"], api), "request")
    for status, response in op["responses"].items():
        yield from media(resolve(response, api), status)


def parameter_names(params, location, required):
    names = []
    for param in params:
        if param["in"] != location or param.get("required", False) != required:
            continue
        name = param["name"]
        values = param.get("schema", {}).get("enum", [])
        if location == "query" and len(values) == 1:
            name += "=" + str(values[0])
        names.append(name)
    return names


def operations(api, ws):
    for methods in api["paths"].values():
        for op in methods.values():
            link = urlsplit(op["externalDocs"]["url"])
            params = [resolve(p, api) for p in op.get("parameters", [])]
            yield (API / link.path).resolve(), link.fragment, {
                "name": op["operationId"], "access": [op["x-access"], ACCESS_KO[op["x-access"]]],
                "required": parameter_names(params, "header", True),
                "optional": parameter_names(params, "header", False),
                "requiredQuery": parameter_names(params, "query", True),
                "optionalQuery": parameter_names(params, "query", False),
                "choices": list(views(op, api)),
            }

    # Attach replies to the sections that document how to obtain them.
    sections = {}
    replies = {"error": "errors", "left": "leave", "pong": "ping"}
    for group in ("Join", "Action", "ServerFrame"):
        for ref in ws["$defs"][group]["oneOf"]:
            properties = resolve(ref, ws)["properties"]
            kind = properties["type"]["const"]
            section = replies.get(kind, kind)
            sections.setdefault(slug(section), []).append({
                "status": group, "message": properties.get("mode", properties["type"])["const"],
                "schema": ref,
            })
    for section, choices in sections.items():
        yield API / "websocket.md", section, {"choices": choices}


def attach(docs, library, assets):
    try:
        import yaml
    except ModuleNotFoundError as error:
        if error.name != "yaml":
            raise
        print("Skipping inline schema views. Install PyYAML to include them.")
        return
    api = yaml.safe_load(read(API / "openapi.yaml"))
    ws = json.loads(read(API / "websocket.schema.json"))
    schemas = {"http": api["components"]["schemas"], "ws": ws["$defs"]}
    entries = {}
    for page, anchor, entry in operations(api, ws):
        family = "http" if "name" in entry else "ws"
        key = entry.get("name", "ws-" + anchor)
        if key in entries:
            raise ValueError(f"Duplicate schema view {key}")
        words = [key]
        for group in ("required", "optional", "requiredQuery", "optionalQuery"):
            words.extend(entry.get(group, []))
        for choice in entry["choices"]:
            schema = choice["schema"]
            root = api if family == "http" else ws
            fields = resolve(schema, root)
            words.extend(fields.get("properties", {}))
            # Keep the fields of each response variant searchable.
            for variant in fields.get("oneOf", []):
                words.extend(resolve(variant, root).get("properties", {}))
            for name in references(schema):
                if name not in schemas[family]:
                    raise ValueError(f"Missing {family} schema {name}")
                words.append(name)
        entries[key] = entry
        index = next(i for i, part in enumerate(library[page]) if part["id"] == anchor)
        for path in (page, companion(page)):
            headings = [t for t in docs[path] if t.type == "heading_open"]
            headings[index].attrSet("data-contract", key)
            library[path][index]["text"] += " " + " ".join(dict.fromkeys(words))
            library[path][index]["operation"] = key
    data = json.dumps({"operations": entries, **schemas}, ensure_ascii=False, separators=(",", ":"))
    (assets / "contracts.js").write_text("const manualContracts = " + data + ";\n", encoding="utf-8")
    shutil.copyfile(ROOT / "docs/tools/reference.js", assets / "reference.js")
