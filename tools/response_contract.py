"""Extract the supported response-schema subset from the local OpenAPI."""
import json
import sys

import yaml


def schema(spec, components):
    spec = {key: value for key, value in spec.items()
            if key not in {"title", "description", "example", "examples"}}
    if "$ref" in spec:
        ref = spec.pop("$ref")
        if spec or not ref.startswith("#/components/schemas/"):
            raise ValueError(f"Unsupported schema reference: {ref}")
        return schema(components[ref.rsplit("/", 1)[-1]], components)
    if "anyOf" in spec:
        choices = spec.pop("anyOf")
        if spec or len(choices) != 2 or choices[1] != {"type": "null"}:
            raise ValueError(f"Unsupported union: {choices}")
        return schema(choices[0], components) | {"nullable": True}

    kind = spec.pop("type")
    result = {"type": kind}
    if kind == "object":
        fields = spec.pop("properties", {})
        required = spec.pop("required", [])
        result["properties"] = {key: schema(value, components) for key, value in fields.items()}
        result["required"] = sorted(required)
        extra = spec.pop("additionalProperties", True)
        result["additionalProperties"] = schema(extra, components) if isinstance(extra, dict) else extra
    if kind == "array":
        result["items"] = schema(spec.pop("items"), components)
    if "const" in spec:
        result["values"] = [spec.pop("const")]
    if "enum" in spec:
        result["values"] = sorted(spec.pop("enum"))
    for key in ("minLength", "maxLength", "maxItems", "pattern", "format", "minimum"):
        if key in spec:
            result[key] = spec.pop(key)
    if spec:
        raise ValueError(f"Unsupported response keywords: {spec}")
    return result


def main(path):
    with open(path, encoding="utf-8") as source:
        document = yaml.safe_load(source)
    components = document["components"]["schemas"]
    operations = {}
    for path, item in document["paths"].items():
        for method, operation in item.items():
            if method not in {"get", "post", "put", "patch", "delete", "head", "options", "trace"}:
                continue
            for media, content in operation["responses"]["200"]["content"].items():
                operations[f"{method.upper()} {path} {media}"] = schema(content["schema"], components)
    json.dump(operations, sys.stdout)


if __name__ == "__main__":
    main(sys.argv[1])
