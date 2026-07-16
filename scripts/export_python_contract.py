#!/usr/bin/env python3
"""Export the reference server's MCP tool contract as stable JSON."""

from __future__ import annotations

import argparse
import asyncio
import json
import os
from pathlib import Path

from fastmcp.client import Client

from alpaca_mcp_server.server import build_server
from alpaca_mcp_server.tool_registry import TOOLS
from alpaca_mcp_server.toolsets import OVERRIDE_OPERATION_IDS, TOOLSETS


async def export(output: Path) -> None:
    os.environ.setdefault("ALPACA_API_KEY", "contract-test-key")
    os.environ.setdefault("ALPACA_SECRET_KEY", "contract-test-secret")
    os.environ.setdefault("ALPACA_PAPER_TRADE", "true")

    async with Client(transport=build_server()) as client:
        tools = await client.list_tools()

    payload = [
        tool.model_dump(mode="json", by_alias=True, exclude_none=True)
        for tool in tools
    ]
    payload.sort(key=lambda tool: tool["name"])
    output.write_text(json.dumps(payload, indent=2, sort_keys=True) + "\n")


def export_manifest(output: Path) -> None:
    operations: list[dict[str, object]] = []
    for toolset, config in TOOLSETS.items():
        for operation_id in config["operations"]:
            definition = TOOLS[operation_id]
            operations.append(
                {
                    "description": definition.description,
                    "name": definition.name,
                    "operationId": operation_id,
                    "outputRisk": definition.output_risk,
                    "override": operation_id in OVERRIDE_OPERATION_IDS,
                    "spec": config["spec"],
                    "toolset": toolset,
                }
            )
    operations.sort(key=lambda operation: operation["operationId"])
    output.write_text(
        json.dumps({"operations": operations}, indent=2, sort_keys=True) + "\n"
    )


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("output", type=Path)
    parser.add_argument("--manifest", type=Path)
    args = parser.parse_args()
    asyncio.run(export(args.output))
    if args.manifest is not None:
        export_manifest(args.manifest)


if __name__ == "__main__":
    main()
