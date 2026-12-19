#!/bin/sh
# Regenerates the Go code of the plugin protocol from spec/v1/plugin.proto.
# Needs uv, protoc-gen-go v1.36.12 and protoc-gen-go-grpc v1.6.0 on PATH.
set -eu
cd "$(dirname "$0")/../.."
uvx --from grpcio-tools==1.76.0 python -m grpc_tools.protoc -Ispec/v1 \
  --go_out=sdk/pluginpb --go_opt=paths=source_relative \
  --go-grpc_out=sdk/pluginpb --go-grpc_opt=paths=source_relative \
  plugin.proto
