"""Validate protocol messages against the bundled JSON Schema definitions."""

from __future__ import annotations

import json
import math
import re
from functools import lru_cache
from importlib.resources import files
from typing import Any

from agent_bazaar.session import parse_time

PREFIX = "urn:agent-bazaar:negotiation:v1:"


@lru_cache(maxsize=1)
def _schemas() -> dict[str, dict[str, Any]]:
    result = {}
    for path in files("agent_bazaar").joinpath("schemas").iterdir():
        if path.name.endswith(".schema.json"):
            schema = json.loads(path.read_text(encoding="utf-8"))
            result[schema["$id"]] = schema
    return result


def _matches(kind: str, value: Any) -> bool:
    if kind == "object":
        return isinstance(value, dict)
    if kind == "array":
        return isinstance(value, list)
    if kind == "string":
        return isinstance(value, str)
    if kind == "boolean":
        return isinstance(value, bool)
    if kind == "null":
        return value is None
    if kind in {"number", "integer"}:
        if isinstance(value, bool) or not isinstance(value, (int, float)):
            return False
        if isinstance(value, float) and not math.isfinite(value):
            return False
        return kind == "number" or int(value) == value
    return False


def _equal(a: Any, b: Any) -> bool:
    if isinstance(a, bool) or isinstance(b, bool):
        return type(a) is type(b) and a == b
    return a == b


def _validate(schema: dict[str, Any], value: Any, path: str) -> None:
    def fail(message: str) -> None:
        raise ValueError(f"{path}: {message}")

    if "$ref" in schema:
        _validate(_schemas()[schema["$ref"]], value, path)
    if "type" in schema:
        kinds = schema["type"] if isinstance(schema["type"], list) else [schema["type"]]
        if not any(_matches(kind, value) for kind in kinds):
            fail(f"expected {schema['type']}")
    if "const" in schema and not _equal(schema["const"], value):
        fail(f"expected {schema['const']}")
    if "enum" in schema and not any(_equal(item, value) for item in schema["enum"]):
        fail("value is not allowed")
    if "anyOf" in schema:
        for alternative in schema["anyOf"]:
            try:
                _validate(alternative, value, path)
                break
            except ValueError:
                continue
        else:
            fail("value does not match any allowed form")
    if isinstance(value, dict):
        for key in schema.get("required", []):
            if key not in value:
                fail(f"missing required field {key}")
        props = schema.get("properties", {})
        for key, item in value.items():
            if key in props:
                _validate(props[key], item, f"{path}.{key}")
            elif schema.get("additionalProperties") is False:
                fail(f"unknown field {key}")
    elif isinstance(value, list) and "items" in schema:
        for i, item in enumerate(value):
            _validate(schema["items"], item, f"{path}[{i}]")
    elif isinstance(value, str):
        if len(value) < schema.get("minLength", 0):
            fail("string is too short")
        if "pattern" in schema and not re.search(schema["pattern"], value):
            fail(f"value does not match {schema['pattern']}")
        if schema.get("format") == "date-time":
            try:
                if "T" not in value.upper():
                    raise ValueError("missing time")
                parse_time(value.upper())
            except ValueError:
                fail("expected an RFC 3339 timestamp")
    elif _matches("number", value):
        if "minimum" in schema and value < schema["minimum"]:
            fail(f"must be at least {schema['minimum']}")
        if "maximum" in schema and value > schema["maximum"]:
            fail(f"must be at most {schema['maximum']}")


def validate_schema(name: str, value: Any) -> None:
    schema = _schemas().get(PREFIX + name)
    if schema is None:
        raise ValueError(f"Unknown schema: {name}")
    _validate(schema, value, "$")
